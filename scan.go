package main

// Quét mạng gia đình (v0.3): kiểm soát thiết bị nào đang online trong
// mạng nhà, lưu thiết bị + ghi chú, cảnh báo thiết bị lạ, và xem thiết
// bị đang sử dụng nhóm nội dung gì qua nhật ký DNS lọc (nếu bố mẹ bật).
//
// An toàn: chỉ quét dải mạng riêng (private) trong nhà, không quét ra
// internet, không thử đăng nhập thiết bị — chỉ kiểm tra cổng dịch vụ
// phổ biến có mở hay không và đọc bảng ARP của chính laptop.
// Loại thiết bị/hãng là ĐOÁN theo MAC (OUI), tên máy và cổng mở.

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// --- Cấu hình + thiết bị đã lưu ---

type ScanConfig struct {
	Range       string `json:"range"`        // CIDR, rỗng = tự nhận từ laptop
	IntervalMin int    `json:"interval_min"` // phút giữa 2 lần tự quét
	Auto        bool   `json:"auto"`         // tự quét định kỳ
}

func defaultScanConfig() ScanConfig {
	return ScanConfig{Range: "", IntervalMin: 5, Auto: true}
}

type NetEvent struct {
	At     time.Time `json:"at"`
	Online bool      `json:"online"`
}

type NetDevice struct {
	ID        string     `json:"id"`
	MAC       string     `json:"mac"`
	IP        string     `json:"ip"`
	Hostname  string     `json:"hostname"`
	Vendor    string     `json:"vendor"`     // hãng đoán theo OUI
	KindGuess string     `json:"kind_guess"` // loại đoán: dien-thoai|tv|camera|modem|may-tinh|khac
	KindWhy   string     `json:"kind_why"`   // căn cứ đoán
	OpenPorts []int      `json:"open_ports"`
	Online    bool       `json:"online"`
	FirstSeen time.Time  `json:"first_seen"`
	LastSeen  time.Time  `json:"last_seen"`
	History   []NetEvent `json:"history"`
	// Phần bố mẹ tự đặt:
	Name      string `json:"name"`       // tên tự đặt
	Note      string `json:"note"`       // ghi chú tự do
	OwnerType string `json:"owner_type"` // be | nguoi-nha | khach | chua-ro
	KidID     string `json:"kid_id"`
	Trusted   bool   `json:"trusted"`
	Saved     bool   `json:"saved"` // đã lưu/đã biết, không cảnh báo lạ nữa
}

type NetAlert struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	MAC    string    `json:"mac"`
	IP     string    `json:"ip"`
	Detail string    `json:"detail"`
	Acked  bool      `json:"acked"`
}

const maxNetAlerts = 200
const maxNetHistory = 100

type scanStatus struct {
	Scanning  bool      `json:"scanning"`
	Range     string    `json:"range"`
	Done      int       `json:"done"`
	Total     int       `json:"total"`
	Found     int       `json:"found"`
	LastScan  time.Time `json:"last_scan"`
	LastError string    `json:"last_error"`
}

type scanRuntime struct {
	mu     sync.Mutex
	status scanStatus
}

// --- Dải mạng ---

func isPrivateIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	switch {
	case ip4[0] == 10:
		return true
	case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
		return true
	case ip4[0] == 192 && ip4[1] == 168:
		return true
	case ip4[0] == 127: // loopback, cho kiểm thử trên chính laptop
		return true
	}
	return false
}

// parseScanRange phân tích CIDR mạng nhà, trả danh sách IP cần quét.
// Chỉ chấp nhận mạng riêng, tối đa 1024 địa chỉ để không nghẽn mạng.
func parseScanRange(s string) ([]string, string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, "", fmt.Errorf("chưa có dải mạng")
	}
	if !strings.Contains(s, "/") {
		s += "/32"
	}
	ip, ipnet, err := net.ParseCIDR(s)
	if err != nil {
		return nil, "", fmt.Errorf("dải mạng không đúng dạng CIDR, ví dụ 192.168.1.0/24")
	}
	_ = ip
	base := ipnet.IP.To4()
	if base == nil || !isPrivateIPv4(base) {
		return nil, "", fmt.Errorf("chỉ quét mạng riêng trong nhà (192.168.x.x, 10.x.x.x, 172.16–31.x.x), không quét ra internet")
	}
	ones, bits := ipnet.Mask.Size()
	if bits != 32 || ones < 22 {
		return nil, "", fmt.Errorf("dải mạng quá rộng, tối đa /22 (khoảng 1000 thiết bị); mạng nhà thường là /24")
	}
	total := 1 << (32 - ones)
	var hosts []string
	start, end := 0, total-1
	if ones < 31 { // bỏ địa chỉ mạng + broadcast
		start, end = 1, total-2
	}
	for i := start; i <= end; i++ {
		addr := make(net.IP, 4)
		v := ipToUint32(base) + uint32(i)
		addr[0], addr[1], addr[2], addr[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
		hosts = append(hosts, addr.String())
	}
	return hosts, ipnet.String(), nil
}

func ipToUint32(ip net.IP) uint32 {
	ip4 := ip.To4()
	return uint32(ip4[0])<<24 | uint32(ip4[1])<<16 | uint32(ip4[2])<<8 | uint32(ip4[3])
}

// detectScanRange tự nhận dải mạng nhà từ địa chỉ IP của laptop.
func detectScanRange() string {
	ifaces, _ := net.Interfaces()
	best := ""
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || !isPrivateIPv4(ip4) || ip4[0] == 127 {
				continue
			}
			ones, _ := ipnet.Mask.Size()
			if ones < 24 { // mạng rộng: thu về /24 quanh laptop cho nhẹ
				ones = 24
			}
			mask := net.CIDRMask(ones, 32)
			network := ip4.Mask(mask)
			candidate := fmt.Sprintf("%s/%d", network.String(), ones)
			if strings.HasPrefix(candidate, "192.168.") {
				return candidate // ưu tiên mạng nhà phổ biến nhất
			}
			if best == "" {
				best = candidate
			}
		}
	}
	return best
}

// localMACs: MAC của chính laptop theo IP, để hiện đúng thiết bị này.
func localMACs() map[string]string {
	out := map[string]string{}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if len(ifc.HardwareAddr) == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				out[ipnet.IP.String()] = strings.ToUpper(ifc.HardwareAddr.String())
			}
		}
	}
	return out
}

// --- Hãng theo OUI (3 byte đầu MAC) ---

var ouiVendors = map[string]string{}

func regOUI(vendor string, prefixes ...string) {
	for _, p := range prefixes {
		ouiVendors[p] = vendor
	}
}

func init() {
	regOUI("Apple", "00:03:93", "00:0A:27", "00:0A:95", "00:0D:93", "00:10:FA", "00:11:24",
		"00:14:51", "00:16:CB", "00:17:F2", "00:19:E3", "00:1B:63", "00:1C:B3", "00:1D:4F",
		"00:1E:52", "00:1E:C2", "00:1F:5B", "00:1F:F3", "00:21:E9", "00:22:41", "00:23:12",
		"00:23:32", "00:23:6C", "00:23:DF", "00:24:36", "00:25:00", "00:25:4B", "00:25:BC",
		"00:26:08", "00:26:4A", "00:26:B0", "00:26:BB", "3C:07:54", "3C:15:C2", "40:6C:8F",
		"48:60:BC", "54:26:96", "58:55:CA", "60:03:08", "60:33:4B", "60:69:44", "64:20:0C",
		"64:76:BA", "68:5B:35", "6C:40:08", "70:56:81", "78:31:C1", "7C:6D:62", "80:E6:50",
		"84:38:35", "84:78:8B", "88:1F:A1", "8C:2D:AA", "90:72:40", "98:01:A7", "9C:04:EB",
		"A4:5E:60", "A8:86:DD", "AC:BC:32", "B8:17:C2", "B8:78:2E", "BC:52:B7", "C8:2A:14",
		"CC:08:E0", "D0:23:DB", "D4:9A:20", "DC:2B:61", "E0:B9:BA", "E4:CE:8F", "EC:35:86",
		"F0:18:98", "F0:DB:E2", "F4:1B:A1", "F4:F1:5A", "FC:25:3F")
	regOUI("Samsung", "00:00:F0", "00:02:78", "00:07:AB", "00:09:18", "00:0D:AE", "00:12:47",
		"00:12:FB", "00:13:77", "00:15:99", "00:15:B9", "00:16:32", "00:16:6B", "00:16:6C",
		"00:17:C9", "00:17:D5", "00:18:AF", "00:1A:8A", "00:1B:98", "00:1C:43", "00:1D:25",
		"00:1D:F6", "00:1E:7D", "00:1E:E1", "00:1E:E2", "00:1F:CC", "00:1F:CD", "00:20:D8",
		"00:21:19", "00:21:4C", "00:21:D1", "00:21:D2", "00:23:39", "00:23:99", "00:23:D6",
		"00:23:D7", "00:24:54", "00:24:90", "00:24:91", "00:24:E9", "00:25:38", "00:25:66",
		"00:25:67", "00:26:37", "00:26:5D", "00:26:5F", "5C:3C:27", "78:1F:DB", "8C:77:12",
		"9C:02:98", "B4:07:F9", "C0:BD:D1", "E8:50:8B", "F4:09:D8")
	regOUI("Xiaomi", "34:CE:00", "64:09:80", "64:CC:2E", "68:DF:DD", "74:23:44", "78:11:DC",
		"7C:1D:D9", "8C:BE:BE", "98:FA:E3", "A0:86:C6", "AC:C1:EE", "B0:E2:35", "C4:6A:B7",
		"D4:97:0B", "F0:B4:29", "F8:A4:5F", "FC:64:BA", "50:64:2B", "58:44:98", "60:AB:67")
	regOUI("LG", "00:1C:62", "00:1E:75", "00:1F:6B", "00:22:A9", "00:24:83", "00:26:E2",
		"00:34:DA", "10:68:3F", "20:3D:BD", "30:76:6F", "34:4D:EA", "40:B0:FA", "58:A2:B5",
		"64:99:5D", "6C:9C:ED", "7C:1C:4E", "98:D6:F7", "A8:16:B2", "B4:E6:2D", "C0:41:F6",
		"CC:2D:8C", "D0:13:FD", "E8:5B:5B", "F8:95:EA")
	regOUI("Sony", "00:01:4A", "00:04:1F", "00:0A:D9", "00:0E:07", "00:13:A9", "00:15:C1",
		"00:16:20", "00:16:B8", "00:18:13", "00:19:63", "00:19:C5", "00:1A:80", "00:1B:59",
		"00:1C:A4", "00:1D:BA", "00:1E:45", "00:1F:E2", "00:23:45", "00:24:BE", "00:25:6E",
		"04:5D:4B", "10:4F:A8", "30:75:12", "54:42:49", "78:C8:81", "84:00:D2", "9C:B7:0D",
		"AC:9B:0A", "B4:52:7E", "D8:D4:3C", "E0:75:7D", "F0:BF:97")
	regOUI("TP-Link", "00:0A:EB", "00:14:78", "00:19:E0", "00:1D:0F", "00:21:27", "00:23:CD",
		"00:25:86", "00:27:19", "14:CC:20", "30:B5:C2", "50:C7:BF", "54:C8:0F", "60:32:B1",
		"64:66:B3", "64:70:02", "6C:E8:73", "74:DA:38", "84:16:F9", "90:F6:52", "98:DA:C4",
		"A0:F3:C1", "AC:84:C6", "B0:4E:26", "C0:25:E9", "C4:6E:1F", "D8:07:B6", "E8:DE:27",
		"EC:08:6B", "F4:EC:38", "FC:75:16")
	regOUI("ZTE (modem Viettel)", "00:15:EB", "00:19:C6", "00:1E:73", "00:22:93", "00:25:12",
		"00:26:ED", "08:18:1A", "34:4B:50", "4C:09:D4", "54:BE:53", "5C:7D:AE", "6C:8D:C1",
		"84:74:2A", "90:5F:2E", "98:13:33", "A4:1B:29", "AC:64:62", "B0:75:D5", "C8:4F:86",
		"D0:7A:B5", "D4:6E:5C", "E0:19:1D", "E4:47:B3", "F4:7D:EF", "FC:C8:97")
	regOUI("Huawei (modem Viettel)", "00:18:82", "00:1E:10", "00:22:A1", "00:25:68", "00:25:9E",
		"04:02:1F", "04:25:C5", "04:9F:CA", "08:19:A6", "08:7A:4C", "0C:37:DC", "0C:45:BA",
		"10:1B:54", "10:47:80", "14:30:04", "18:C5:8A", "1C:1D:67", "20:0B:C7", "24:31:84",
		"28:31:52", "28:6E:D4", "30:87:30", "34:00:A3", "38:BC:1A", "40:4D:8E", "48:46:FB",
		"4C:54:99", "50:01:D9", "54:89:98", "58:1F:28", "5C:4C:A9", "60:DE:44", "64:16:F0",
		"68:89:C1", "6C:02:B6", "70:72:3C", "74:88:2A", "78:1D:BA", "7C:60:97", "80:38:BC",
		"84:A8:E4", "88:44:77", "8C:34:FD", "90:17:AC", "94:04:9C", "98:E7:F4", "9C:28:EF",
		"A0:8C:FD", "A4:99:47", "A8:44:81", "AC:4E:91", "B0:5B:67", "B8:BC:1B", "BC:25:E0",
		"C0:70:09", "C4:07:2F", "C8:14:51", "CC:53:B5", "D0:2D:B3", "D4:40:F0", "D8:49:0B",
		"DC:09:4C", "E0:24:7F", "E4:68:A3", "E8:08:8B", "EC:23:3D", "F0:98:38", "F4:55:9C",
		"F4:C7:14", "F8:01:13", "F8:4A:BF", "FC:48:EF", "FC:87:43")
	regOUI("EZVIZ / Hikvision (camera)", "44:19:B6", "54:C4:15", "58:03:FB", "64:DB:8B",
		"68:6D:BC", "80:BE:AF", "84:9A:40", "8C:E7:48", "94:E1:AC", "A4:14:37", "B4:A3:82",
		"BC:5E:33", "C0:56:E3", "C4:2F:90", "CC:B8:A8", "D4:E8:53", "E0:BA:AD", "E4:24:6C",
		"F8:4D:FC", "28:57:BE")
	regOUI("Dahua (camera)", "3C:EF:8C", "90:02:A9", "A0:BD:1D", "E0:50:8B", "14:A7:8B",
		"24:52:6A", "38:AF:29", "4C:11:BF", "6C:1C:71", "9C:14:63", "BC:32:5F")
	regOUI("Reolink (camera)", "EC:71:DB")
	regOUI("Intel", "00:02:B3", "00:03:47", "00:04:23", "00:07:E9", "00:0C:F1", "00:0E:0C",
		"00:11:11", "00:12:F0", "00:13:02", "00:13:20", "00:13:E8", "00:15:00", "00:15:17",
		"00:16:6F", "00:16:76", "00:16:EA", "00:16:EB", "00:18:DE", "00:19:D1", "00:1B:21",
		"00:1B:77", "00:1C:C0", "00:1D:E0", "00:1E:64", "00:1E:65", "00:1E:67", "00:1F:3B",
		"00:1F:3C", "00:21:5C", "00:21:6A", "00:21:6B", "00:22:FA", "00:22:FB", "00:23:14",
		"00:23:15", "00:24:D6", "00:24:D7", "00:26:C6", "00:26:C7", "3C:F8:62", "5C:51:4F",
		"7C:7A:91", "8C:8D:28", "A0:A8:CD", "AC:7B:A1", "B4:B6:76", "C8:5B:76", "DC:53:60",
		"E4:A7:A0", "F8:16:54")
	regOUI("Dell", "00:06:5B", "00:08:74", "00:0B:DB", "00:0D:56", "00:0F:1F", "00:11:43",
		"00:12:3F", "00:13:72", "00:14:22", "00:15:C5", "00:16:41", "00:18:8B", "00:19:B9",
		"00:1A:A0", "00:1C:23", "00:1D:09", "00:1E:4F", "00:1E:C9", "00:21:70", "00:21:9B",
		"00:22:19", "00:23:AE", "00:24:E8", "00:25:64", "00:26:B9", "18:03:73", "18:DB:F2",
		"34:17:EB", "5C:26:0A", "84:7B:EB", "98:90:96", "B8:AC:6F", "C8:1F:66", "D0:67:E5",
		"F0:4D:A2", "F8:BC:12", "FC:15:B4")
	regOUI("HP", "00:01:E6", "00:02:A5", "00:04:EA", "00:08:02", "00:08:83", "00:08:C7",
		"00:0A:57", "00:0B:CD", "00:0D:9D", "00:0E:7F", "00:0F:20", "00:10:83", "00:10:E3",
		"00:11:0A", "00:11:85", "00:12:79", "00:13:21", "00:14:38", "00:14:C2", "00:15:60",
		"00:16:35", "00:17:A4", "00:18:FE", "00:19:BB", "00:1A:4B", "00:1B:78", "00:1C:C4",
		"00:1D:D8", "00:1E:0B", "00:1F:29", "00:21:5A", "00:22:64", "00:23:7D", "00:24:81",
		"00:25:B3", "00:26:55", "2C:44:FD", "38:EA:A7", "40:B0:34", "6C:C2:17", "80:C1:6E",
		"9C:B6:54", "A0:48:1C", "B4:B5:2F", "C8:D9:D2", "E4:11:5B", "FC:15:B4")
	regOUI("Lenovo", "00:12:FE", "00:16:D3", "00:19:D5", "00:1B:24", "00:1C:25", "00:1D:72",
		"00:1E:37", "00:21:CC", "00:24:7E", "00:26:2D", "28:D2:44", "3C:97:0E", "54:EE:75",
		"5C:93:A2", "60:67:20", "68:F7:28", "7C:5C:F8", "8C:16:45", "98:FA:9B", "A4:DB:30",
		"B8:88:E3", "C8:5B:76", "DC:53:60", "E8:2A:EA", "F0:76:1C")
	regOUI("Microsoft", "00:03:FF", "00:0D:3A", "00:12:5A", "00:15:5D", "00:17:FA", "00:1D:D8",
		"00:22:48", "00:25:AE", "28:18:78", "48:50:73", "58:82:A8", "60:45:BD", "7C:1E:52",
		"94:9F:3F", "B4:0E:DE", "C0:33:5E", "DC:B4:C4", "E4:1D:2D")
	regOUI("Google", "00:1A:11", "3C:5A:B4", "54:60:09", "6C:AD:F8", "94:EB:2C", "A4:77:33",
		"B0:2A:43", "D8:6C:63", "E4:F0:42", "F4:F5:D8", "F4:F5:E8")
	regOUI("Amazon", "00:BB:3A", "0C:47:C9", "10:AE:60", "18:74:2E", "34:D2:70", "38:F7:3D",
		"40:B4:CD", "44:00:49", "4C:EF:C0", "50:DC:E7", "68:37:E9", "74:75:48", "84:D6:D0",
		"8C:3B:AD", "A0:02:DC", "AC:63:BE", "B4:7C:9C", "C4:7D:46", "CC:9E:A2", "F0:27:2D",
		"F0:D2:F1", "FC:65:DE")
	regOUI("Espressif (thiết bị IoT)", "24:0A:C4", "24:62:AB", "24:6F:28", "30:AE:A4",
		"3C:71:BF", "54:5A:A6", "5C:CF:7F", "68:C6:3A", "7C:9E:BD", "84:0D:8E", "84:CC:A8",
		"84:F3:EB", "90:97:D5", "A0:20:A6", "A4:CF:12", "AC:67:B2", "B4:E6:2D", "BC:DD:C2",
		"C4:4F:33", "CC:50:E3", "D8:A0:1D", "DC:4F:22", "E8:DB:84", "EC:94:CB", "F0:08:D1",
		"FC:F5:C4")
	regOUI("Raspberry Pi", "28:CD:C1", "B8:27:EB", "D8:3A:DD", "DC:A6:32", "E4:5F:01")
	regOUI("OPPO", "04:BD:88", "0C:8F:FF", "18:31:BF", "1C:48:CE", "24:1B:44", "28:25:36",
		"34:2E:B6", "3C:8B:F6", "44:37:6F", "4C:2E:5E", "54:92:BE", "5C:41:E7", "64:CC:2E",
		"6C:5A:B5", "74:AC:5F", "78:02:F8", "84:11:9E", "8C:0D:76", "94:87:E0", "98:AA:FC",
		"A0:28:ED", "A4:50:46", "AC:CF:5C", "B4:8B:19", "BC:E6:85", "C4:36:6C", "CC:6D:A0",
		"D4:63:C6", "E0:63:DA", "E4:A4:71", "EC:2E:98", "F0:79:59", "F4:6A:BC", "FC:8B:97")
	regOUI("Vivo", "10:2A:B3", "1C:DA:27", "20:47:DA", "28:BE:9B", "34:6B:5B", "3C:CB:7C",
		"44:31:92", "4C:8B:EF", "54:92:BE", "58:A6:39", "60:1D:9D", "6C:72:20", "74:04:F1",
		"78:44:76", "84:9D:C2", "8C:79:F5", "94:D0:29", "9C:99:A0", "A4:71:74", "AC:BD:0B",
		"B4:9D:0B", "BC:2D:EF", "C8:2E:47", "D0:AA:5B", "D8:63:75", "E4:47:90", "EC:01:EE",
		"F4:29:81", "FC:3F:DB")
	regOUI("Realme", "04:C8:07", "0C:9D:92", "18:93:7F", "24:FD:0D", "34:75:C3", "44:5E:CD",
		"54:14:FD", "64:D4:BD", "74:40:BE", "84:5A:81", "94:65:2D", "A4:9B:4F", "B4:4B:D2",
		"C4:AA:CB", "D4:53:83", "E4:70:B8", "F4:8C:EB")
	regOUI("Asus", "00:0C:6E", "00:11:2F", "00:11:D8", "00:13:D4", "00:14:85", "00:15:F2",
		"00:17:31", "00:18:F3", "00:19:66", "00:1A:92", "00:1B:FC", "00:1D:60", "00:1E:8C",
		"00:1F:C6", "00:22:15", "00:23:54", "00:24:8C", "00:26:18", "08:60:6E", "10:BF:48",
		"14:DA:E9", "1C:87:2C", "2C:56:DC", "30:85:A9", "38:D5:47", "40:16:7E", "50:46:5D",
		"54:04:A6", "60:45:CB", "70:8B:CD", "74:D0:2B", "78:24:AF", "88:D7:F6", "90:E6:BA",
		"9C:5C:8E", "AC:22:0B", "B0:6E:BF", "BC:AE:C5", "C8:60:00", "D8:50:E6", "E0:3F:49",
		"F0:79:59", "F8:32:E4")
	regOUI("Acer", "00:02:3F", "00:0B:6A", "00:0C:76", "00:0D:61", "00:0E:9B", "00:10:DC",
		"00:13:8F", "00:14:A4", "00:15:58", "00:16:36", "00:17:08", "00:18:8D", "00:19:7D",
		"00:1A:73", "00:1B:24", "00:1C:25", "00:1D:72", "00:1E:37", "00:1F:16", "00:21:CC",
		"00:22:5F", "00:23:81", "00:24:7E", "00:26:2D", "40:61:86", "48:5A:B6", "74:DE:2B",
		"98:22:EF", "B8:70:F4", "C8:5B:76", "E0:CA:94", "F8:0F:41")
	regOUI("TCL", "00:1A:40", "10:1D:C0", "34:29:12", "48:2C:6A", "54:9B:12", "6C:2E:85",
		"78:9A:18", "88:6B:6E", "98:9B:CB", "A8:DB:03", "B8:2A:72", "C8:9C:DC", "D4:61:FE",
		"E8:6F:38", "F4:6D:04")
	regOUI("Hisense", "00:0C:E7", "08:6D:41", "18:7A:93", "24:1B:44", "34:31:C4", "44:8A:5B",
		"54:9B:12", "68:27:37", "78:9A:18", "8C:79:F5", "98:6C:F5", "A8:5B:F7", "B8:2A:72",
		"C8:9C:DC", "D4:61:FE", "E8:6F:38", "F4:6D:04", "FC:8B:97")
}

// vendorByMAC đoán hãng theo OUI; MAC ngẫu nhiên (locally administered)
// do điện thoại/TV hiện đại tự sinh thì không đoán được hãng.
func vendorByMAC(mac string) string {
	mac = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
	if len(mac) < 8 {
		return ""
	}
	if v, ok := ouiVendors[mac[:8]]; ok {
		return v
	}
	// Bit locally-administered: ký tự hex thứ 2 thuộc 2/6/A/E.
	if len(mac) >= 2 && strings.ContainsRune("26AE", rune(mac[1])) {
		return "MAC ngẫu nhiên (điện thoại/TV tự sinh)"
	}
	return "Chưa rõ hãng"
}

// --- Đoán loại thiết bị ---

func hasPort(ports []int, p int) bool {
	for _, x := range ports {
		if x == p {
			return true
		}
	}
	return false
}

// guessKind đoán loại thiết bị theo cổng mở + tên máy + hãng.
// Trả về loại và căn cứ; giao diện ghi rõ đây là đoán.
func guessKind(hostname, vendor string, ports []int, ip, modemIP string) (string, string) {
	h := strings.ToLower(hostname)
	v := strings.ToLower(vendor)
	switch {
	case ip != "" && modemIP != "" && ip == modemIP:
		return "modem", "địa chỉ IP của modem đã khai báo"
	case hasPort(ports, 554) || hasPort(ports, 37777) || hasPort(ports, 8000):
		return "camera", "mở cổng camera RTSP/đầu ghi (554/8000/37777)"
	case strings.Contains(v, "camera") || strings.Contains(h, "camera") ||
		strings.Contains(h, "ezviz") || strings.Contains(h, "ipc") ||
		strings.Contains(h, "yoosee") || strings.Contains(h, "hikvision"):
		return "camera", "hãng/tên máy giống camera IP"
	case hasPort(ports, 62078):
		return "dien-thoai", "mở cổng đồng bộ iPhone/iPad (62078)"
	case hasPort(ports, 8009):
		return "tv", "mở cổng Cast của Android TV (8009)"
	case strings.Contains(h, "iphone") || strings.Contains(h, "galaxy") ||
		strings.Contains(h, "redmi") || strings.Contains(h, "poco") ||
		strings.Contains(h, "oppo") || strings.Contains(h, "vivo") ||
		strings.Contains(h, "realme"):
		return "dien-thoai", "tên máy giống điện thoại"
	case strings.Contains(h, "ipad") || strings.Contains(h, "tablet"):
		return "may-tinh-bang", "tên máy giống máy tính bảng"
	case strings.Contains(h, "tv") || strings.Contains(h, "bravia") ||
		strings.Contains(h, "webos") || strings.Contains(h, "androidtv") ||
		strings.Contains(h, "chromecast"):
		return "tv", "tên máy giống TV"
	case strings.Contains(h, "router") || strings.Contains(h, "gateway") ||
		strings.Contains(h, "modem") || strings.Contains(v, "modem viettel") ||
		strings.Contains(v, "tp-link"):
		return "modem", "hãng/tên máy giống modem/router"
	case hasPort(ports, 3389) || hasPort(ports, 445):
		return "may-tinh", "mở cổng chia sẻ/điều khiển máy tính (445/3389)"
	case strings.Contains(h, "desktop") || strings.Contains(h, "laptop") ||
		strings.Contains(h, "macbook") || strings.Contains(h, "imac") ||
		strings.Contains(v, "intel") || strings.Contains(v, "dell") ||
		strings.Contains(v, "lenovo") || strings.Contains(v, "microsoft"):
		return "may-tinh", "hãng/tên máy giống máy tính"
	case strings.Contains(v, "apple") || strings.Contains(v, "samsung") ||
		strings.Contains(v, "xiaomi") || strings.Contains(v, "oppo") ||
		strings.Contains(v, "vivo") || strings.Contains(v, "realme"):
		return "dien-thoai", "hãng điện thoại/TV, chưa phân biệt được chắc chắn"
	case strings.Contains(v, "lg") || strings.Contains(v, "sony") ||
		strings.Contains(v, "tcl") || strings.Contains(v, "hisense"):
		return "tv", "hãng TV/điện tử gia dụng"
	case strings.Contains(v, "mac ngẫu nhiên"):
		return "dien-thoai", "MAC ngẫu nhiên thường là điện thoại/TV hiện đại"
	}
	return "khac", "chưa đủ dấu hiệu để đoán"
}

func kindLabel(kind string) string {
	switch kind {
	case "dien-thoai":
		return "Điện thoại"
	case "tv":
		return "TV"
	case "camera":
		return "Camera"
	case "modem":
		return "Modem/router"
	case "may-tinh":
		return "Máy tính"
	case "may-tinh-bang":
		return "Máy tính bảng"
	}
	return "Chưa rõ"
}

// --- Bảng ARP ---

var arpMACRe = regexp.MustCompile(`(?i)([0-9a-f]{2}[:-]){5}[0-9a-f]{2}`)

// parseARPTable đọc bảng ARP (Linux /proc/net/arp hoặc `arp -a` Windows/macOS)
// thành map IP -> MAC chuẩn hoá.
func parseARPTable(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil || ip.To4() == nil {
			// Windows: dòng có thể bắt đầu bằng khoảng trắng, IP vẫn là field đầu.
			continue
		}
		m := arpMACRe.FindString(line)
		if m == "" {
			continue
		}
		mac, err := normalizeMAC(m)
		if err != nil || mac == "00:00:00:00:00:00" || mac == "FF:FF:FF:FF:FF:FF" {
			continue
		}
		// Linux /proc/net/arp: cột flags 0x0 = mục chưa hoàn chỉnh, bỏ qua.
		if len(fields) >= 3 && strings.HasPrefix(fields[2], "0x") && fields[2] == "0x0" {
			continue
		}
		out[fields[0]] = mac
	}
	return out
}

func readARPTable() map[string]string {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/net/arp"); err == nil {
			return parseARPTable(string(raw))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "arp", "-a").Output()
	if err != nil {
		return map[string]string{}
	}
	return parseARPTable(string(out))
}

// --- Dò thiết bị ---

type probeResult struct {
	IP        string
	Online    bool
	OpenPorts []int
	Hostname  string
}

// Cổng kiểm tra nhẹ: chỉ nối thử, không đăng nhập, không gửi dữ liệu.
var probePorts = []int{80, 443, 554, 8000, 37777, 445, 3389, 62078, 8009, 8080, 5555, 22}

// probeHost kiểm tra một IP: nối TCP tới các cổng phổ biến.
// Nối được = cổng mở; bị từ chối ngay (RST) = máy đang bật nhưng cổng đóng;
// hết thời gian chờ ở mọi cổng = coi như offline (hoặc tường lửa chặn hết).
func probeHost(ip string) probeResult {
	res := probeResult{IP: ip}
	for _, p := range probePorts {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(p)), 350*time.Millisecond)
		if err == nil {
			conn.Close()
			res.Online = true
			res.OpenPorts = append(res.OpenPorts, p)
			continue
		}
		if strings.Contains(err.Error(), "refused") ||
			strings.Contains(err.Error(), "actively refused") ||
			strings.Contains(err.Error(), "reset") {
			res.Online = true
		}
	}
	if res.Online {
		res.Hostname = lookupHostname(ip)
	}
	return res
}

func lookupHostname(ip string) string {
	if name := netbiosName(ip); name != "" {
		return name
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err == nil && len(names) > 0 {
		return strings.TrimSuffix(names[0], ".")
	}
	return ""
}

// netbiosName hỏi tên NetBIOS (UDP 137) — máy Windows/TV nhiều máy trả lời.
func netbiosName(ip string) string {
	conn, err := net.DialTimeout("udp", net.JoinHostPort(ip, "137"), 400*time.Millisecond)
	if err != nil {
		return ""
	}
	defer conn.Close()
	// Gói NBSTAT hỏi tên "*" (mã hoá NetBIOS).
	query := []byte{
		0x82, 0x28, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x20, 0x43, 0x4b, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
		0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
		0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x00,
		0x00, 0x21, 0x00, 0x01,
	}
	conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := conn.Write(query); err != nil {
		return ""
	}
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil || n < 57 {
		return ""
	}
	// Sau header 12 + tên hỏi 34 + type/class 4 + TTL/rdlen 6 = 56, rồi số tên.
	count := int(buf[56])
	off := 57
	for i := 0; i < count && off+18 <= n; i++ {
		name := strings.TrimSpace(string(buf[off : off+15]))
		suffix := buf[off+15]
		flags := buf[off+16]
		if suffix == 0x00 && flags&0x80 == 0 && name != "" {
			return name
		}
		off += 18
	}
	return ""
}

// --- Chạy quét + hợp nhất kết quả ---

// startScan chạy quét nền nếu chưa có lượt quét nào đang chạy.
func (a *App) startScan(rangeOverride string) (scanStatus, error) {
	a.scan.mu.Lock()
	if a.scan.status.Scanning {
		st := a.scan.status
		a.scan.mu.Unlock()
		return st, nil
	}
	a.scan.mu.Unlock()

	a.mu.Lock()
	rng := strings.TrimSpace(rangeOverride)
	if rng == "" {
		rng = strings.TrimSpace(a.store.Scan.Range)
	}
	a.mu.Unlock()
	if rng == "" {
		rng = detectScanRange()
	}
	if rng == "" {
		return scanStatus{}, fmt.Errorf("không tự nhận được dải mạng nhà từ laptop, hãy điền tay ví dụ 192.168.1.0/24")
	}
	hosts, normalized, err := parseScanRange(rng)
	if err != nil {
		return scanStatus{}, err
	}

	a.scan.mu.Lock()
	a.scan.status = scanStatus{Scanning: true, Range: normalized, Total: len(hosts)}
	st := a.scan.status
	a.scan.mu.Unlock()

	go a.runScan(hosts, normalized)
	return st, nil
}

func (a *App) runScan(hosts []string, normalized string) {
	probe := a.scanProbeFn
	if probe == nil {
		probe = probeHost
	}
	results := make([]probeResult, len(hosts))
	sem := make(chan struct{}, 48) // giới hạn song song, không nghẽn mạng
	var wg sync.WaitGroup
	for i, ip := range hosts {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = probe(ip)
			a.scan.mu.Lock()
			a.scan.status.Done++
			if results[i].Online {
				a.scan.status.Found++
			}
			a.scan.mu.Unlock()
		}(i, ip)
	}
	wg.Wait()

	arp := readARPTable()
	for ip, mac := range localMACs() {
		arp[ip] = mac
	}
	// Máy có trong ARP nhưng dò TCP không thấy (tường lửa chặn cổng):
	// vẫn coi là online nếu ARP vừa được làm mới bởi lượt dò.
	for i := range results {
		if !results[i].Online {
			if _, ok := arp[results[i].IP]; ok && a.scanProbeFn == nil {
				// Chỉ tin ARP khi IP thuộc dải quét và mục ARP còn mới;
				// parseARPTable đã bỏ mục chưa hoàn chỉnh trên Linux.
				results[i].Online = true
			}
		}
	}

	a.mu.Lock()
	a.applyScanResults(results, arp, time.Now())
	a.saveLocked()
	a.mu.Unlock()

	a.scan.mu.Lock()
	a.scan.status.Scanning = false
	a.scan.status.LastScan = time.Now()
	a.scan.mu.Unlock()
}

// applyScanResults hợp nhất kết quả quét vào danh sách đã lưu.
// Thiết bị mới chưa từng lưu/tin cậy -> cảnh báo thiết bị lạ.
func (a *App) applyScanResults(results []probeResult, arp map[string]string, now time.Time) {
	seenMAC := map[string]bool{}
	seenIP := map[string]bool{}
	for _, r := range results {
		if !r.Online {
			continue
		}
		mac := arp[r.IP]
		var dev *NetDevice
		if mac != "" {
			dev = a.netDeviceByMAC(mac)
		}
		if dev == nil {
			dev = a.netDeviceByIP(r.IP)
		}
		vendor := ""
		if mac != "" {
			vendor = vendorByMAC(mac)
		}
		kind, why := guessKind(r.Hostname, vendor, r.OpenPorts, r.IP, a.store.Modem.IP)
		if dev == nil {
			a.store.NetDevices = append(a.store.NetDevices, NetDevice{
				ID: randID("net-"), MAC: mac, IP: r.IP, Hostname: r.Hostname,
				Vendor: vendor, KindGuess: kind, KindWhy: why,
				OpenPorts: r.OpenPorts, Online: true,
				FirstSeen: now, LastSeen: now,
				History:   []NetEvent{{At: now, Online: true}},
				OwnerType: "chua-ro",
			})
			dev = &a.store.NetDevices[len(a.store.NetDevices)-1]
			a.addNetAlert(dev, now)
		} else {
			wasOnline := dev.Online
			if mac != "" {
				dev.MAC = mac
			}
			dev.IP = r.IP
			if r.Hostname != "" {
				dev.Hostname = r.Hostname
			}
			if vendor != "" {
				dev.Vendor = vendor
			}
			dev.KindGuess, dev.KindWhy = kind, why
			if len(r.OpenPorts) > 0 {
				dev.OpenPorts = r.OpenPorts
			}
			dev.Online = true
			dev.LastSeen = now
			if !wasOnline {
				dev.History = appendNetHistory(dev.History, NetEvent{At: now, Online: true})
			}
		}
		if dev.MAC != "" {
			seenMAC[dev.MAC] = true
		}
		seenIP[r.IP] = true
	}
	// Thiết bị trong dải quét không thấy nữa -> offline.
	scanned := map[string]bool{}
	for _, r := range results {
		scanned[r.IP] = true
	}
	for i := range a.store.NetDevices {
		d := &a.store.NetDevices[i]
		if !d.Online {
			continue
		}
		if seenIP[d.IP] || (d.MAC != "" && seenMAC[d.MAC]) {
			continue
		}
		if scanned[d.IP] {
			d.Online = false
			d.History = appendNetHistory(d.History, NetEvent{At: now, Online: false})
		}
	}
}

func appendNetHistory(h []NetEvent, e NetEvent) []NetEvent {
	h = append(h, e)
	if len(h) > maxNetHistory {
		h = h[len(h)-maxNetHistory:]
	}
	return h
}

func (a *App) addNetAlert(dev *NetDevice, now time.Time) {
	detail := "Thiết bị lạ mới xuất hiện: " + kindLabel(dev.KindGuess)
	if dev.Vendor != "" {
		detail += " · " + dev.Vendor
	}
	if dev.Hostname != "" {
		detail += " · " + dev.Hostname
	}
	detail += " · " + dev.IP
	if dev.MAC != "" {
		detail += " · " + dev.MAC
	}
	a.notifyEvent("thiet-bi-la", "⚠️ Thiết bị lạ vào mạng nhà", detail)
	a.store.NetAlerts = append(a.store.NetAlerts, NetAlert{
		ID: randID("alert-"), At: now, MAC: dev.MAC, IP: dev.IP, Detail: detail,
	})
	if len(a.store.NetAlerts) > maxNetAlerts {
		a.store.NetAlerts = a.store.NetAlerts[len(a.store.NetAlerts)-maxNetAlerts:]
	}
}

func (a *App) netDeviceByMAC(mac string) *NetDevice {
	for i := range a.store.NetDevices {
		if a.store.NetDevices[i].MAC != "" && a.store.NetDevices[i].MAC == mac {
			return &a.store.NetDevices[i]
		}
	}
	return nil
}

func (a *App) netDeviceByIP(ip string) *NetDevice {
	for i := range a.store.NetDevices {
		if a.store.NetDevices[i].IP == ip {
			return &a.store.NetDevices[i]
		}
	}
	return nil
}

func (a *App) netDeviceByID(id string) *NetDevice {
	for i := range a.store.NetDevices {
		if a.store.NetDevices[i].ID == id {
			return &a.store.NetDevices[i]
		}
	}
	return nil
}

func (a *App) getScanStatus() scanStatus {
	a.scan.mu.Lock()
	defer a.scan.mu.Unlock()
	return a.scan.status
}

// autoScanLoop tự quét định kỳ theo cấu hình (mặc định 5 phút).
func (a *App) autoScanLoop() {
	time.Sleep(8 * time.Second) // chờ phần mềm ổn định, quét lượt đầu
	for {
		a.mu.Lock()
		cfg := a.store.Scan
		a.mu.Unlock()
		st := a.getScanStatus()
		if cfg.Auto && cfg.IntervalMin > 0 && !st.Scanning &&
			(st.LastScan.IsZero() || time.Since(st.LastScan) >= time.Duration(cfg.IntervalMin)*time.Minute) {
			a.startScan("")
		}
		time.Sleep(30 * time.Second)
	}
}

// --- Đang sử dụng gì (qua nhật ký DNS lọc) ---

// classifyDomain xếp tên miền vào nhóm nội dung để bố mẹ xem thiết bị
// đang dùng gì. Chỉ là tên miền/nhóm, không thấy nội dung HTTPS.
func classifyDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	for _, cat := range filterCategories {
		if _, ok := matchAny(domain, cat.Domains); ok {
			return cat.Label
		}
	}
	extra := []struct {
		label   string
		domains []string
	}{
		{"Học tập", []string{"khanacademy.org", "vio.edu.vn", "olm.vn", "hocmai.vn",
			"moon.vn", "tuyensinh247.com", "loigiaihay.com", "vietjack.com",
			"duolingo.com", "quizlet.com", "wikipedia.org", "hoc24.vn",
			"vndoc.com", "tailieu.vn", "123doc.net", "edumall.vn", "topica.vn"}},
		{"Tìm kiếm", []string{"google.com", "google.com.vn", "bing.com",
			"duckduckgo.com", "coccoc.com", "yahoo.com"}},
		{"Tin tức", []string{"vnexpress.net", "tuoitre.vn", "thanhnien.vn",
			"dantri.com.vn", "vietnamnet.vn", "kenh14.vn", "24h.com.vn",
			"baomoi.com", "zingnews.vn", "laodong.vn", "tienphong.vn"}},
		{"Mua sắm", []string{"shopee.vn", "lazada.vn", "tiki.vn", "sendo.vn",
			"amazon.com", "thegioididong.com", "dienmayxanh.com", "fptshop.com.vn"}},
		{"Nhắn tin, gọi video", []string{"zalo.me", "messenger.com", "whatsapp.com",
			"telegram.org", "zoom.us", "meet.google.com", "teams.microsoft.com"}},
		{"Nhạc", []string{"spotify.com", "nhaccuatui.com", "zingmp3.vn",
			"soundcloud.com", "apple.com"}},
	}
	for _, g := range extra {
		if _, ok := matchAny(domain, g.domains); ok {
			return g.label
		}
	}
	if strings.HasSuffix(domain, ".edu.vn") || strings.HasSuffix(domain, ".edu") {
		return "Học tập"
	}
	return "Khác"
}

type usageSummary struct {
	ClientIP string         `json:"client_ip"`
	Device   string         `json:"device"`
	Total    int            `json:"total"`
	Blocked  int            `json:"blocked"`
	Groups   map[string]int `json:"groups"`
	Recent   []BlockEntry   `json:"recent"`
}

// usageByDevice tổng hợp nhật ký DNS theo IP thiết bị (mới nhất trước).
// Chỉ có dữ liệu khi bố mẹ bật ghi truy cập hoặc có trang bị chặn.
func usageByDevice(log []BlockEntry) []usageSummary {
	byIP := map[string]*usageSummary{}
	var order []string
	sorted := append([]BlockEntry{}, log...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].At.After(sorted[j].At) })
	for _, e := range sorted {
		u, ok := byIP[e.ClientIP]
		if !ok {
			u = &usageSummary{ClientIP: e.ClientIP, Device: e.Device, Groups: map[string]int{}}
			byIP[e.ClientIP] = u
			order = append(order, e.ClientIP)
		}
		u.Total++
		if e.Blocked {
			u.Blocked++
		}
		u.Groups[classifyDomain(e.Domain)]++
		if len(u.Recent) < 15 {
			u.Recent = append(u.Recent, e)
		}
	}
	out := make([]usageSummary, 0, len(order))
	for _, ip := range order {
		out = append(out, *byIP[ip])
	}
	return out
}

package com.quangdev.kids.agent

import android.app.Activity
import android.app.UiModeManager
import android.content.Context
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.text.InputType
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

/**
 * Dựng giao diện bằng code (không XML layout) cho gọn và dễ kiểm soát
 * focus điều khiển TV: mọi nút/ô nhập đều focusable, chữ lớn trên TV.
 */
object Ui {

    val NAVY: Int = Color.parseColor("#0F2A4A")
    val NAVY_DARK: Int = Color.parseColor("#0A1E36")
    val ACCENT: Int = Color.parseColor("#F2B705")
    val BG: Int = Color.parseColor("#F4F7FB")
    val CARD: Int = Color.WHITE
    val TEXT_MAIN: Int = Color.parseColor("#16283C")
    val TEXT_MUTED: Int = Color.parseColor("#5B6B7C")
    val OK_GREEN: Int = Color.parseColor("#1E8E4F")
    val WARN_RED: Int = Color.parseColor("#C0392B")

    fun isTv(context: Context): Boolean {
        val uiMode = context.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager
        if (uiMode?.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION) return true
        return context.packageManager.hasSystemFeature("android.software.leanback")
    }

    /** Hệ số phóng chữ: TV ngồi xa nên chữ to hơn. */
    fun fontScale(context: Context): Float = if (isTv(context)) 1.35f else 1.0f

    fun dp(context: Context, value: Int): Int =
        TypedValue.applyDimension(
            TypedValue.COMPLEX_UNIT_DIP, value.toFloat(), context.resources.displayMetrics
        ).toInt()

    fun rootScroll(activity: Activity): Pair<ScrollView, LinearLayout> {
        val scroll = ScrollView(activity).apply {
            setBackgroundColor(BG)
            isFillViewport = true
        }
        val column = LinearLayout(activity).apply {
            orientation = LinearLayout.VERTICAL
            val pad = dp(activity, 20)
            setPadding(pad, pad, pad, pad)
        }
        scroll.addView(
            column,
            ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT
            )
        )
        return scroll to column
    }

    fun title(context: Context, text: String): TextView = TextView(context).apply {
        this.text = text
        textSize = 26f * fontScale(context)
        setTypeface(typeface, Typeface.BOLD)
        setTextColor(NAVY)
    }

    fun heading(context: Context, text: String): TextView = TextView(context).apply {
        this.text = text
        textSize = 19f * fontScale(context)
        setTypeface(typeface, Typeface.BOLD)
        setTextColor(TEXT_MAIN)
        val top = dp(context, 18)
        setPadding(0, top, 0, dp(context, 6))
    }

    fun body(context: Context, text: String, color: Int = TEXT_MAIN): TextView =
        TextView(context).apply {
            this.text = text
            textSize = 16f * fontScale(context)
            setTextColor(color)
            setLineSpacing(0f, 1.25f)
            setPadding(0, dp(context, 4), 0, dp(context, 4))
        }

    fun card(context: Context): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        background = rounded(CARD, dp(context, 14).toFloat(), Color.parseColor("#D9E2EE"))
        val pad = dp(context, 16)
        setPadding(pad, pad, pad, pad)
        layoutParams = LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        ).apply { topMargin = dp(context, 10) }
    }

    private fun rounded(fill: Int, radius: Float, stroke: Int? = null): GradientDrawable =
        GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = radius
            setColor(fill)
            if (stroke != null) setStroke(2, stroke)
        }

    /** Nền nút có viền vàng khi được focus bằng điều khiển TV. */
    private fun buttonBackground(context: Context, fill: Int): StateListDrawable {
        val radius = dp(context, 12).toFloat()
        val focused = GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = radius
            setColor(fill)
            setStroke(dp(context, 3), ACCENT)
        }
        val normal = rounded(fill, radius)
        return StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), focused)
            addState(intArrayOf(android.R.attr.state_pressed), focused)
            addState(intArrayOf(), normal)
        }
    }

    fun primaryButton(context: Context, text: String, onClick: () -> Unit): Button =
        Button(context).apply {
            this.text = text
            textSize = 17f * fontScale(context)
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(Color.WHITE)
            background = buttonBackground(context, NAVY)
            isFocusable = true
            isFocusableInTouchMode = false
            minHeight = dp(context, 54)
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(context, 10) }
            setOnClickListener { onClick() }
        }

    fun secondaryButton(context: Context, text: String, onClick: () -> Unit): Button =
        Button(context).apply {
            this.text = text
            textSize = 16f * fontScale(context)
            setTextColor(NAVY)
            background = buttonBackground(context, Color.parseColor("#E3EBF5"))
            isFocusable = true
            isFocusableInTouchMode = false
            minHeight = dp(context, 50)
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(context, 8) }
            setOnClickListener { onClick() }
        }

    fun input(
        context: Context,
        hint: String,
        inputType: Int = InputType.TYPE_CLASS_TEXT,
        initial: String = ""
    ): EditText = EditText(context).apply {
        this.hint = hint
        this.inputType = inputType
        setText(initial)
        textSize = 17f * fontScale(context)
        setTextColor(TEXT_MAIN)
        setHintTextColor(TEXT_MUTED)
        background = rounded(Color.WHITE, dp(context, 10).toFloat(), Color.parseColor("#B9C8DB"))
        val pad = dp(context, 14)
        setPadding(pad, pad, pad, pad)
        isFocusable = true
        layoutParams = LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        ).apply { topMargin = dp(context, 8) }
    }

    fun statusLine(context: Context, ok: Boolean, text: String): TextView =
        body(context, (if (ok) "✓ " else "• ") + text, if (ok) OK_GREEN else WARN_RED)

    fun centerText(context: Context, text: String, sizeSp: Float, color: Int): TextView =
        TextView(context).apply {
            this.text = text
            textSize = sizeSp * fontScale(context)
            gravity = Gravity.CENTER
            setTextColor(color)
            setLineSpacing(0f, 1.25f)
        }

    fun spacer(context: Context, heightDp: Int): View = View(context).apply {
        layoutParams = LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, dp(context, heightDp)
        )
    }
}

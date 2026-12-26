plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.quangdev.kids.agent"
    compileSdk = 34

    defaultConfig {
        applicationId = "com.quangdev.kids.agent"
        minSdk = 26
        targetSdk = 34
        versionCode = 5
        versionName = "0.5"

        // Vietnamese UI only for now; keeps the APK small.
        resourceConfigurations += listOf("vi", "en")
    }

    buildTypes {
        release {
            // Trial build: keep it simple and debuggable. Before any public
            // release, create a real signing key (see README) and enable
            // minification.
            isMinifyEnabled = false
            isShrinkResources = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
        debug {
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

dependencies {
    // Only AndroidX dependency: EncryptedSharedPreferences for the agent token.
    // Everything else uses the Android framework (HttpURLConnection + org.json)
    // to keep the agent light and easy to audit.
    implementation("androidx.security:security-crypto:1.1.0-alpha06")
}

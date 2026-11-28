# gomobile's Go runtime finds these classes and methods by name over JNI.
-keep class go.** { *; }
-keep class io.github.dovvai.groovee.bridge.** { *; }

# window.GrooveeBridge: the page calls these by name.
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

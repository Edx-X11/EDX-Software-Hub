# EDX Hub for Android

The store as an app, for phones and tablets with Android 8 or newer. It shows the apps that fit, puts them on, and looks for updates once a day.

## Putting it on

1. Open the store's website on your phone and get **EDX Hub**.
2. Open the download. Android asks whether your browser may install apps: allow it.
3. The first time you get an app in EDX Hub, Android asks the same about EDX Hub.

## Updates

- With Android 12 or newer, apps you got from EDX Hub update without Android asking again. Switch on **Update apps by themselves on Wi-Fi** and you needn't press anything.
- On older versions, Android asks about each one.

## What it checks

- The store's list has to be signed with the store's own key, and can't be older than one it's already seen or more than 45 days old.
- Each download has to be exactly the file the store checked. Only then does Android see it.
- Android itself only updates an app if the same key signed it. If yours is signed by another one, such as an old test version, EDX Hub says so. Removing that copy also deletes what it has saved.

## What it asks for, and why

| Permission | Why |
|---|---|
| Install and remove apps | It's a store. Android still asks you about anything new |
| See installed apps | To tell which of the store's apps you have. It never leaves the phone |
| Internet | The list, the pictures and the downloads |
| Notifications | To say when there's an update. You can say no |
| Run in the background | To finish a download while you do something else, and to look once a day |

There's no account, and nothing about you or your phone is collected.

## Building it

`ANDROID_HOME=~/Android/Sdk android/build.sh 0.1.0 hub.apk` needs the Android SDK and a JDK, and nothing else. `android/test/store.sh` makes a pretend store and `android/test/try.sh` uses the app on an emulator with it.

A release signs the app with `packaging/android-key.enc`, which the secret `ANDROID_KEY_PASSWORD` opens. The first release with that secret makes the key. Never change the password or the key after that: every phone would turn the next update down.

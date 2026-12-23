# 0005. Group locations by platform; add Flutter and Android caches

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

We now also look after Flutter and Android caches:

| Platform | Location | Path |
| --- | --- | --- |
| Flutter | Pub cache | `~/.pub-cache` |
| Android | Android Studio | `~/Library/Caches/Google/AndroidStudio*` |
| Android | Gradle caches | `~/.gradle/caches` |
| Android | Gradle wrapper | `~/.gradle/wrapper/dists` |
| Android | Gradle daemon | `~/.gradle/daemon` |

That makes ten locations. A flat list is hard to scan, and users think in terms of the
platform they work on.

`~/Library/Caches/Google` is shared: it also holds Chrome's cache (1.9 GB on the first machine
we checked).

## Decision

- `cleanup.Defaults` returns `[]cleanup.Group`, each with a platform name and its sources,
  shown in the order Flutter, iOS, Android. The sidebar shows each platform with its total, and
  its locations under it. Keys `1`–`3` jump to a platform. The sidebar scrolls in small windows.
- Locations are labelled with their platform, e.g. "Android › Gradle caches", in the panel title,
  the confirmation prompt and error messages.
- The confirmation prompt has one line per platform, naming the locations involved, so it stays
  short no matter how many locations are selected.
- Android Studio uses `cleanup.Folder` rooted at `~/Library/Caches/Google` with `WithPrefix("AndroidStudio")`.
  Items outside the prefix are neither listed nor deletable: `Folder.Delete` checks the prefix
  too, so Chrome's cache can never be removed by this tool.
- The Gradle wrapper location is rooted at `wrapper/dists`, so items are distributions
  (`gradle-8.14-bin`) instead of a single `dists` folder.

## Consequences

- Deleting from `~/.gradle/caches` or `~/.gradle/daemon` while a Gradle daemon or build is running
  can break that build. `./gradlew --stop` before cleaning avoids this. We do not detect running daemons yet.
- Deleting `~/.pub-cache/bin` removes globally activated Dart tools (`dart pub global activate`),
  and deleting `hosted` means `flutter pub get` downloads packages again.
- Deleting Gradle wrapper distributions means the next build downloads Gradle again.

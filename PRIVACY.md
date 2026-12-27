# Kaidy Privacy Policy

**Last updated:** December 27, 2026

Kaidy is a free, non-commercial, open-source anime tracking and player client that runs locally on your own device.

## 1. Data We Collect
Kaidy does **not** operate any central backend servers, analytics, advertising SDKs, or user databases. The developer of Kaidy never collects, receives, stores, or sells your personal data.

## 2. Third-Party Account Integrations (MyAnimeList & AniList)
If you choose to link a **MyAnimeList** or **AniList** account:
- Authentication uses the official OAuth 2.0 flow directly between your device and MyAnimeList (`myanimelist.net` / `api.myanimelist.net`) or AniList (`anilist.co` / `graphql.anilist.co`).
- Your OAuth access token and refresh token are encrypted and stored **locally on your own device** inside your local Kaidy data directory.
- Kaidy accesses only your anime list and watch-progress data in order to display your library and update episode progress/status when you watch or edit entries.
- No tokens or account data are ever transmitted to Kaidy's developer or any unrelated third party.

## 3. Local Storage
Kaidy stores configuration settings, watch history, cached list metadata, and optional local downloads exclusively on your device. You can delete all stored data at any time by removing your local Kaidy config/data directory or uninstalling the app.

## 4. Revoking Access
You can disconnect MyAnimeList or AniList inside Kaidy Settings at any time (which immediately deletes the local token), and you can also revoke Kaidy's access from your MyAnimeList or AniList account settings.

## 5. Contact
For questions or privacy requests, open an issue on the project repository:
https://github.com/v4vytsc-bit/kaidy/issues

# My Team Macarena Wing - Red Bull Style

Version 1.1.0-test.1 — by UnorthodoxStoneNDmodding

Adds a Red Bull-style Macarena rear-wing animation to 2026 My Team cars, with reverse 160-degree rotation and adjustable visual travel time from 0 to 500 ms. Animation speed can be changed during play without affecting car performance or liveries.

Uses Swofty Launcher’s managed rear-wing render binding.

Adds optional support for More Engine Suppliers 1.0.0, including its generated 2026 My Team car archives. Enable both add-ons in the same profile. This is a test build awaiting in-game confirmation.

## Compatibility

Windows, Steam F1 25 build 26566308, official 2026 season content, Swofty Launcher 1.10.30 or later. The DLL accepts only the exact supported executable and render instructions. EA and other game builds are not supported. All five My Team engine variants are targeted.

## Install and adjust

Drop the ZIP onto Swofty Launcher, then enable My Team Macarena Wing - Red Bull Style.

Visual wing travel (ms) ranges from 0 to 500 in 50 ms steps, default 250. Higher values are slower. Zero removes added smoothing and follows the game's normal render fraction. Use Reset to defaults to select 250 if you already saved another value.

The slider applies during play, normally within 250 ms, from the launcher profile that started the session. Changing another profile does not affect the current session. If a launcher update leaves repeated values beyond 500, fully exit and reopen Swofty Launcher to refresh its cached slider control.

Only visual rear-flap travel is adjusted. Simulation opening speed, aerodynamic response and performance settings are retained. No livery textures, materials or car models are supplied. Disable this addon and launch again to remove its changes.

## Credits and licenses

- Mod author: UnorthodoxStoneNDmodding.
- MildtDesign created More Engine Suppliers. Its files are read from your installation during a build.
- Klaus Post and the Go Authors provide the Zstandard decoder and Go runtime used by the launcher helper. Their licence notices are included.
- Swofty Pty Ltd: SDK integration and the JSON reader used by live slider synchronization. Required Notice: Copyright Swofty Pty Ltd (ACN 665 787 244). The included JSON reader is covered by licenses/Swofty-PolyForm-Noncommercial.txt. See https://github.com/Swofty-Developments/SwoftyLauncher.
- The included wing icon is original artwork made for this mod.

Third-party components are used under their included licenses. This package contains no game executable, game archives/database, extracted livery assets or team logos. Dependency credits do not change the mod author.

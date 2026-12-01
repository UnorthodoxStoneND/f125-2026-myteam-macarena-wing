# More Engine Suppliers integration

The launcher helper supports More Engine Suppliers 1.0.0 as an optional installed add-on. It reads the enabled state from Swofty's host API. With the supplier add-on off, it returns no operations.

Swofty runs build helpers concurrently. A load-order entry orders the resulting operations but does not serialize the helpers. This integration runs the installed supplier helper against a private copy of its settings in this add-on's cache. It forwards read-only game-file host calls and lets the supplier helper resolve the active engines, sounds and capacity limits. Its normal build remains responsible for the actual engine database and car archive operations. The private snapshot is removed after extracting the wing fragments.

Only generated 2026 car copies in that fresh snapshot are patched. The helper returns two erp.replace-resource operations per car, for the VTF angle and regenerated TSMD statistics. Unchanged source assets and settings are never written. Suppliers reusing standard car archives receive the existing registry angle edit.

Build and test with Go 1.24.5 or later:

```powershell
python helper/build.py
```

The script keeps module and compiler caches inside the ignored .deps and .verify directories. It writes bin/mes-wing-helper.exe and a hash-bound verification report used by the packager.

The installed supplier helper is used as a dependency and is not redistributed. Any future More Engine Suppliers version needs a compatibility review before removing the version guard.

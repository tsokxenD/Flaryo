# Windows installer appearance

The dark sidebar is an original static, locally embedded 328 × 628 RGB bitmap. The mark is Flaryo’s existing project icon, and the other graphics are simple route lines; no page assets, remote fonts or installer extensions are downloaded. The NSIS script uses native, DPI-aware dialog units and system fonts for all interactive text. Windows controls and title bar can differ from a design preview.

The first screen selects a location and three actual per-user settings: Desktop shortcut, Start menu shortcut and Run at sign-in. On an upgrade, the registered directory is locked in place. The initial checkbox states are read from the registered shortcuts and current Run value. The installer never replaces an unrelated Run value or a modified shortcut. A separate finish-page checkbox may start Flaryo. There is no taskbar pinning or installation of WebView2. Cancel before pressing Install; file extraction uses the standard NSIS progress page.

## Windows VM smoke checks (run before distribution where available)

With a disposable non-administrator profile on Windows 10/11 x64, test at 100%, 150% and 200% DPI. Check focus order and Enter/Esc. Cancel on the first screen: no shortcut, application or Run change should exist. Try a fresh local parent directory; selecting a nonempty unrelated Flaryo folder must be refused. Try both checked and unchecked states for each shortcut and Run; the Registry/links should match the controls. Reinstall and remove while preserving a user-modified shortcut or foreign Run value. Test a prior Emberlane installation, and keep the same installation location, owner marker, settings and uninstaller identity. Finally, verify that Flaryo remains stopped when the launch checkbox is not selected. Never run this smoke test on a personal profile.

The program files installed by the main section and their removal list are generated from the same payload. To inspect a finished installer without changing a computer, extract it with 7-Zip and compare every source file’s SHA-256 plus the embedded `$PLUGINSDIR/modern-wizard.bmp` against `flaryo-rail.bmp`.

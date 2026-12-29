# Publishing to GitHub

This file describes the recommended GitHub settings for the first public release. Nothing in this repository publishes automatically.

## Suggested repository settings

- **Repository name:** `Enhanced-DualSense-Haptics-Linux`
- **Description:** `Native Linux port of Enhanced PS5 DualSense Haptics: Go hub and bridge, Qt 6 / QML GUI and one AppImage for BeamNG.drive on Nobara/Fedora (KDE Plasma, Wayland/X11).`
- **Website:** leave empty or link to the upstream Windows project.
- **Visibility:** Public
- **Default branch:** `main`
- **Topics:** `dualsense`, `dualsense-haptics`, `adaptive-triggers`, `beamng`, `beamng-drive`, `linux`, `fedora`, `nobara`, `kde-plasma`, `wayland`, `qt6`, `qml`, `golang`, `appimage`, `haptics`, `gamepad`

Enable **Private vulnerability reporting** in Settings → Code security so `SECURITY.md` works. GitHub Actions needs no secrets or paid services.

## First push

From the prepared repository folder:

```bash
git init -b main
git add .
git commit -m "Enhanced DualSense Haptics for Linux v1.0.2"
git remote add origin https://github.com/OWNER/REPO.git
git push -u origin main
git tag -a v1.0.2 -m "Enhanced DualSense Haptics for Linux v1.0.2"
git push origin v1.0.2
```

Replace `OWNER/REPO` with your repository path.

## Create the GitHub release

1. Open the repository's **Releases** page and click **Draft a new release**.
2. Choose the tag `v1.0.2` (or create it there).
3. Set the title to `Enhanced DualSense Haptics for Linux v1.0.2`.
4. Paste the content of `RELEASE_NOTES_v1.0.2.md` from the release package as the description.
5. Upload these files as release assets:
   - `Enhanced-DualSense-Linux-x86_64.AppImage`
   - `Enhanced-DualSense-Linux-v1.0.2-Source.zip`
   - `SHA256SUMS`
6. Keep **Set as the latest release** enabled and click **Publish release**.

If you upload from the terminal instead of the web page:

```bash
gh release create v1.0.2 \
  Enhanced-DualSense-Linux-x86_64.AppImage \
  Enhanced-DualSense-Linux-v1.0.2-Source.zip \
  SHA256SUMS \
  --title "Enhanced DualSense Haptics for Linux v1.0.2" \
  --notes-file RELEASE_NOTES.md
```

Do not commit the prepared `release/` folder or the AppImage to the repository. Both are ignored by `.gitignore`. Source-code archives that GitHub generates automatically are not part of this release; publish the prepared source ZIP instead.

# Forge

A lightweight 3D model editor for Windows. Forge is a single native program with its own software renderer: no
runtime to install, no graphics driver requirements, and it works fully offline.

Forge is made by Rajpartap Singh Randhawa, publishing as EmberForge Labs.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/images/vertices-light.png">
    <img alt="Forge editing a model in the Vertices view" src="docs/images/vertices-dark.png" width="900">
  </picture>
</p>

## What it does

* Edit vertices and faces: place vertices with one click (the Place tool), move them with the mouse or exact values,
  hide the vertex dots when they are in the way, and join vertices into triangle faces.
* Edit UVs and paint straight onto the model, with reference pictures and guides behind the views.
* Mesh tools: symmetry, proportional editing, edge tools, selection tools, parts, measuring, a mesh health check,
  snapshots, a Preflight check before exporting, and a command palette.
* Add meshes from a set of shapes, or turn a picture into a mesh with Mesh from Picture.
* Cloth tools: shape and fit garments, and drape a sheet onto the model with pins, gravity and wind, then record the
  fall as an animation.
* Plugins: add tools, shapes, themes, export presets and file types made by other people.
* Open and save model files: `.xml` scenes, `.obj`, `.stl`, `.ply`, `.off`, `.glb`, `.gltf`, and Forge's own `.forge`
  project files (which keep reference pictures together with the model).
* Export pictures and a turntable GIF of the model.
* Light and dark themes (following Windows by default) and a choice of accent colors.
* Your work is saved automatically to `%APPDATA%\Forge` and restored on the next start.

Forge itself makes no network connections. Plugins are separate from Forge: a data-only plugin cannot connect to
anything, while a program plugin is a separate program that runs with your Windows rights, so add only plugins you
trust. The Manual Book inside the app (Help menu) explains every screen.

## Screenshots

<table>
  <tr>
    <td><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/home-light.png"><img alt="The Home screen" src="docs/images/home-dark.png"></picture></td>
    <td><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/drape-light.png"><img alt="Draping a sheet onto a model" src="docs/images/drape-dark.png"></picture></td>
  </tr>
  <tr>
    <td align="center">Home</td>
    <td align="center">Cloth: Drape</td>
  </tr>
  <tr>
    <td><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/uv-editor-light.png"><img alt="The UV editor" src="docs/images/uv-editor-dark.png"></picture></td>
    <td><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/paint-model-light.png"><img alt="Painting on the model" src="docs/images/paint-model-dark.png"></picture></td>
  </tr>
  <tr>
    <td align="center">UV editor</td>
    <td align="center">Painting on the model</td>
  </tr>
  <tr>
    <td colspan="2"><picture><source media="(prefers-color-scheme: light)" srcset="docs/images/plugins-light.png"><img alt="The Plugins page" src="docs/images/plugins-dark.png"></picture></td>
  </tr>
  <tr>
    <td colspan="2" align="center">Plugins</td>
  </tr>
</table>

## Download

Ready-made builds, when published, are on the [Releases](../../releases) page: `Forge-Setup.exe` (a per-user installer,
no administrator rights needed) and `Forge.exe` (the same program as a single portable file). Both are 64-bit
Windows 10/11. The builds are not code-signed unless a release says so, so Windows SmartScreen may ask for
confirmation. Compare the SHA-256 value of a download with the one listed in the release notes, if one is given.

## Build from source

You need Windows (or any system with Go cross-compilation), and Go 1.24 or newer. The dependencies are vendored in
`vendor/`, so nothing is downloaded. `build.cmd` does all of the following in one go.

    set GOOS=windows
    set GOARCH=amd64
    set CGO_ENABLED=0

    :: 1. the program
    go build -trimpath -mod=vendor -ldflags "-H windowsgui -s -w" -o Forge.exe ./cmd/forge

    :: 2. pack it into the installer, then build the installer (run mkpayload without the GOOS settings above)
    go run -mod=vendor ./cmd/mkpayload Forge.exe cmd/setup/payload/Forge.exe.gz
    go build -trimpath -mod=vendor -ldflags "-H windowsgui -s -w" -o Forge-Setup.exe ./cmd/setup

A checkout has no `Forge.exe.gz` in `cmd/setup/payload/`; until step 2 has run, an installer built from it reports that
it is incomplete.

Optional code signing: set `FORGE_PFX` (path to your certificate) and `FORGE_PFX_PASSWORD` before running `build.cmd`;
it needs `signtool` from the Windows SDK. Never commit a certificate or private key.

## Project layout

| Folder | What is in it |
|---|---|
| `core/` | Model data, scene XML, OBJ/STL/PLY/OFF/glTF reading and writing, saved state |
| `gfx/` | The software renderer: vector shapes, text, icons |
| `app/` | The interface and all screens |
| `docs/` | Pictures used by this page |
| `assets/` | Fonts, images, the Manual Book pictures and license texts, embedded in the programs |
| `cmd/forge/` | `Forge.exe`: the Win32 window, dialogs, clipboard and notifications |
| `cmd/setup/` | `Forge-Setup.exe`: the installer and uninstaller |
| `cmd/mkpayload/` | Small tool that packs `Forge.exe` into the installer |
| `tools/branding/` | Python scripts that draw the icon and rebuild the Windows resource files |
| `vendor/` | Vendored Go dependencies (`golang.org/x/image`, `golang.org/x/text`) |

## Contributing

Bug reports, ideas and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem,
see [SECURITY.md](SECURITY.md).

## License

Forge's source code is released under the [MIT License](LICENSE): you may use it for any purpose, including commercial
work, and modify and share it as long as the copyright notice and the license text stay with it. Copyright (c) 2026
Rajpartap Singh Randhawa, trading as EmberForge Labs.

What you make with Forge belongs to you. The names Forge and EmberForge Labs and the Forge logo are not part of the
license; see [TRADEMARKS.md](TRADEMARKS.md). Contributions to this repository are licensed under the same MIT License.
Bundled fonts, libraries and icons keep their own licenses: see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
The Privacy Policy and Terms of Use are shown inside the app (Help menu); their text is in `app/legal.go`.

# Forge branding tools

The Forge mark is defined once, as polygons on a 100 x 100 grid, in `geom.py`.

* `app/logogeom.go` carries the same polygons for the in-app vector logo (`app/logo.go`), which follows the theme.
* `mkicons.py` draws the icon in every size and variant (default, dark, light, High Contrast white and black),
  writes `assets/icons/*.ico` and rebuilds `cmd/forge/rsrc_windows_amd64.syso` and `cmd/setup/rsrc_windows_amd64.syso`
  (it keeps their version information and manifest).

Run from the project root with Python 3 and Pillow:

    python3 tools/branding/mkicons.py .

After changing `geom.py`, regenerate `app/logogeom.go` from it as well (the file header says how).

`mkver.py` rewrites the version information (company, description, copyright, file names) in a `.syso`, keeping its icons and manifest:

    python3 tools/branding/mkver.py cmd/setup/rsrc_windows_amd64.syso "Forge Setup" Forge-Setup.exe

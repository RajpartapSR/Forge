package app

// Help > File Formats: every file type Forge reads or writes, what each keeps and leaves out, and the features it works
// with. The same words are the "File formats" chapter of the Manual Book, so the two cannot drift apart.

type fmtSection struct {
	title string
	intro string
	// each point starts with a short label (what it is about) and then the sentence
	points [][2]string
}

var fileFormats = []fmtSection{
	{"Scene XML (.xml)", "A scene file made of vertices and faces, with the reference nodes the scene needs. It is the format Forge was first made for.", [][2]string{
		{"Opening", "Importing adds the vertices and faces to the model you have open. The vertex and face names and the reference node numbers in the file are remembered, so exporting writes them back (Export > Names & Reference Nodes)."},
		{"Saving", "Export > Model Files > Scene XML. Location, Scale, the flip buttons, Doubled mesh and the watermark (File > Watermark) all apply. The file is written as Windows-1251 text."},
		{"Kept", "Vertices and faces, and the names and reference nodes."},
		{"Left out", "Textures, UV layout, colors, parts and reference pictures."},
		{"Works with", "Vertices, Faces, Export, File > Watermark."},
	}},
	{"Mesh OBJ (.obj, with .mtl and pictures)", "The common mesh format. Most 3D programs read and write it.", [][2]string{
		{"Opening", "Importing adds the vertices and faces (a face with more than three corners is cut into triangles) and the UV coordinates. If the file points to a .mtl file and its pictures (.png, .jpg or .gif) in the same folder, they come in as materials. A picture that is not found can be replaced in the Material panel."},
		{"Saving", "Export > Model Files > Mesh OBJ. UV coordinates and textures come along: Forge writes a .mtl file and the pictures next to the .obj, so keep them together in one folder. Location, Scale, the flip buttons and the watermark apply."},
		{"Kept", "Vertices, faces, UV coordinates, materials and their pictures."},
		{"Left out", "Vertex and face names, reference nodes, Doubled mesh, parts and reference pictures."},
		{"Works with", "Vertices, Faces, UV, Paint, the Material panel, Export."},
	}},
	{"STL (.stl)", "The simplest mesh file, read by almost every 3D printing and slicer program.", [][2]string{
		{"Opening", "Importing adds the triangles of a binary or a text STL. Corners that sit at the same place are joined into one vertex, so the model comes in connected."},
		{"Saving", "Export > Model Files > STL. Forge writes a binary STL. Location, Scale, the flip buttons and the watermark apply; the watermark goes into the header of the file. STL has no units, and most programs read one unit as a millimeter."},
		{"Kept", "Vertices and faces."},
		{"Left out", "Textures, UV layout, colors, names, reference nodes, parts and reference pictures."},
		{"Works with", "Vertices, Faces, Export."},
	}},
	{"PLY (.ply)", "A mesh file used by scanning and research tools such as MeshLab and CloudCompare.", [][2]string{
		{"Opening", "Importing reads text and binary PLY files. A face with more than three corners is cut into triangles. Texture coordinates are read when the file has them, and a picture named in a TextureFile comment is loaded from the same folder."},
		{"Saving", "Export > Model Files > PLY. Forge writes a binary PLY. Location, Scale, the flip buttons and the watermark apply; the watermark is written as a comment line in the header."},
		{"Kept", "Vertices and faces (and texture coordinates when you import)."},
		{"Left out", "On export: textures, UV layout, colors, names, reference nodes, parts and reference pictures."},
		{"Works with", "Vertices, Faces, UV, Export."},
	}},
	{"OFF (.off)", "A very small text format used in teaching and research. Any text editor can read it.", [][2]string{
		{"Opening", "Importing reads OFF files, including the colored and normal variants (the colors and normals are skipped). A face with more than three corners is cut into triangles."},
		{"Saving", "Export > Model Files > OFF. Location, Scale, the flip buttons and the watermark apply; the watermark is written as # comment lines."},
		{"Kept", "Vertices and faces."},
		{"Left out", "Textures, UV layout, colors, names, reference nodes, parts and reference pictures."},
		{"Works with", "Vertices, Faces, Export."},
	}},
	{"glTF and GLB (.gltf, .glb)", "The modern format for the web, games and 3D viewers. A .glb holds everything in one binary file; a .gltf is the text version.", [][2]string{
		{"Opening", "Importing places every mesh of the file where its scene puts it, with the UV coordinates and the base color picture of each material. Pictures inside the file come along; a .gltf that points to a .bin file or to picture files finds them in the same folder. A picture that is not found can be replaced in the Material panel."},
		{"Saving", "Export > Model Files > glTF or GLB. Both are written as one self-contained file, with the pictures inside, so there is nothing else to keep with it. Location, Scale, the flip buttons and the watermark apply; the watermark goes into the file's copyright note."},
		{"Direction", "glTF points up along Y while Forge points up along Z. Forge turns the model a quarter turn on the way in and out, so its up stays up and nothing is mirrored."},
		{"Kept", "Vertices, faces, UV coordinates and the textures that are dressed on faces."},
		{"Left out", "Colors, names, reference nodes, parts, reference pictures, and what glTF can hold beyond shape and a texture (animation, skins, lights, cameras)."},
		{"Works with", "Vertices, Faces, UV, Paint, the Material panel, Export."},
	}},
	{"Forge Project (.forge)", "Forge's own file. It keeps your whole model in one file, so you can keep a copy of everything at one moment, move your work to another computer or hand it to someone who uses Forge.", [][2]string{
		{"Saving", "Export > Forge Project, then Save Project. Nothing is written until you pick a name and a folder."},
		{"Opening", "Import Model, drag the file onto the window, or double-click it in Windows (when Forge was installed with Setup). Opening a project replaces the model you have open, so Forge asks first. If the file is damaged or was made by a newer Forge, it says so and changes nothing."},
		{"Kept", "Vertices and faces, colors and materials, textures and UV layout, snapshots, the animation, parts, reference pictures with their size and place, and the names and reference nodes used for export."},
		{"Left out", "Undo steps, and your own settings: theme, accent color, shortcuts and the watermark stay as you set them."},
		{"Works with", "Every editor. Only Forge opens a project, so also export an XML, an OBJ or another mesh format to use the model in another program."},
	}},
	{"Pictures (.png, .jpg, .jpeg, .gif)", "Forge reads pictures for textures and reference pictures, and writes PNG pictures.", [][2]string{
		{"Opening", "Reference pictures (behind the Top, Front or Side view) and texture pictures (UV and Material panels) can be .png, .jpg, .jpeg or .gif."},
		{"Saving", "Export > Picture & Turntable > Picture writes a PNG of the model alone, with a see-through background if you choose. Paint > Save Picture writes the texture you painted as a PNG."},
		{"Works with", "Reference pictures, UV, Paint, Export."},
	}},
	{"Turntable (.gif)", "A short animation of the model turning once. It loops, and most chat tools and web pages play it without any extra software.", [][2]string{
		{"Saving", "Export > Picture & Turntable > Turntable. You choose the length, tilt, shape, size and background. A GIF holds at most 256 colors, so shading looks a little rougher than in a picture."},
		{"Works with", "Export. A turntable cannot be opened again; it is only for showing the model."},
	}},
	{"Crash reports (.txt)", "When Forge recovers from a problem it writes a short report on your computer. A report can be saved as a plain text file.", [][2]string{
		{"Saving", "Help > Crash Reports > Save report. The text explains the problem in plain words and holds no model data and no file names."},
		{"Works with", "Help > Crash Reports. Forge never sends a report anywhere on its own."},
	}},
	{"The folder Forge keeps for you", "Forge saves your work as you go in its own folder (About Us > Open data folder shows where). These files are for Forge, not for opening by hand.", [][2]string{
		{"Files", "state.bin (the mesh), uvs.bin and textures.bin (UV layout and pictures), snapshots.bin, anim.bin, links.json (the links of a scene file), guides.json (guides and the reference mesh), kind.txt (the model kind), parts.txt, references.txt and the reference pictures."},
		{"Backups", "To keep a copy that you can store anywhere, save a Forge Project. A project is one file; the folder is not."},
	}},
	{"Opening files from Windows", "There are four ways to bring a file into Forge.", [][2]string{
		{"Import Model", "On Home, or File > Import Model: pick an .xml, .obj, .stl, .ply, .off, .glb, .gltf or .forge file."},
		{"Drag and drop", "Drop a file onto the Forge window."},
		{"Right-click", "When Forge was installed with Setup, right-click an .xml or .obj file in Explorer and choose Import with Forge (on Windows 11 it is under Show more options, or hold Shift while you right-click), or choose Open with and then Forge. Forge opens and imports it right there; if Forge is already open, the file goes to that window. This does not change which program opens those files by default."},
		{"Double-click", "A .forge project opens in Forge when you double-click it (again, after installing with Setup)."},
	}},
	{"Large files", "Before a model is imported, Forge takes a quick look at the file to see how big it is.", [][2]string{
		{"Heavy models", "A model of roughly more than 40,000 faces or 25,000 vertices may feel slower to edit. Forge says so first and lets you choose Continue anyway or Go back. Nothing changes until you continue."},
		{"Very large", "Above roughly 200,000 faces, or a file over 150 MB, the note says that opening may take a while. A file over 512 MB is not opened at all, to keep Forge steady."},
		{"Tip", "If a model feels slow, a lighter copy with fewer faces is the quickest fix."},
	}},
}

// formatBlocks is the File Formats page.
func formatBlocks() []blk {
	out := []blk{
		intro("Every file type Forge reads or writes, what it keeps, what it leaves out and which features it goes with. Forge never uploads a file: it only reads files you pick and writes where you tell it to."),
		head("At a glance"),
		bul("Scene XML (.xml) and Mesh OBJ (.obj): open and save."),
		bul("STL (.stl), PLY (.ply), OFF (.off), glTF (.gltf) and GLB (.glb): open and save."),
		bul("Forge Project (.forge): open and save. It keeps everything in one file."),
		bul("Pictures (.png, .jpg, .gif): open as textures or reference pictures; save as a PNG."),
		bul("Turntable (.gif) and crash reports (.txt): save only."),
	}
	for _, s := range fileFormats {
		out = append(out, head(s.title), txt(s.intro))
		for _, p := range s.points {
			out = append(out, bul(p[0]+": "+p[1]))
		}
	}
	return out
}

func (a *App) drawFormats(cx, cy, cw, ch float32) {
	a.drawDoc(cx, cy, cw, ch, "File Formats", "What Forge opens and saves, and what each file keeps", formatBlocks(), true)
}

// formatManual is the same text as items of the Manual Book.
func formatManual() []mitem {
	out := []mitem{mLead("Forge works with a few kinds of file. Here is each one: what it keeps, what it leaves out and which features it goes with. Help > File Formats shows the same page inside Forge.")}
	for _, s := range fileFormats {
		out = append(out, mHead(s.title), mPara(s.intro))
		for _, p := range s.points {
			out = append(out, mBullet(p[0]+": "+p[1]))
		}
	}
	out = append(out, mNote("Nothing is uploaded or sent anywhere. Forge reads only the files you pick, drop on it or open from Windows."))
	return out
}

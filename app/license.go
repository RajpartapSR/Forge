package app

// License & Branding: how Forge may be used and how its name and logo may be used. The same words are in TRADEMARKS.md
// in the repository. The installer shows this page too, as a document next to the Terms of Use.

const (
	licenseHolder = "Rajpartap Singh Randhawa"
	licenseSub    = "How you may use Forge, and how its name and logo may be used"
)

func licenseBrandBlocks() []blk {
	return []blk{
		head("The code"),
		txt("Forge's source code is released under the MIT License. Copyright (c) 2026 " + licenseHolder + ", trading as EmberForge Labs. You may use, copy, modify, merge, publish, distribute, sublicense and sell copies of the code, for any purpose, as long as the copyright notice and the license text come with every copy. The full text is in the LICENSE file in the Forge repository."),

		head("Who is EmberForge Labs"),
		txt("EmberForge Labs is the name under which one independent developer, " + licenseHolder + " (GitHub: RajpartapSR), publishes Forge. It is not a company or a registered organization."),

		head("Using Forge"),
		txt("Forge is free for personal, professional and commercial use. You do not need to ask for permission, pay a fee or give credit."),

		head("What you make"),
		txt("Models, textures, pictures and other files you create or export with Forge belong to you. Forge puts no license, fee or credit requirement on them. A watermark is added to an export only if you switch it on yourself. Files made by other people remain under their own rights, whatever program opens them."),

		head("Sharing Forge"),
		txt("You may share the official, unmodified Forge installer free of charge, for example on a download site, a mirror, or together with your own tutorials or tools. Keep it unmodified, and keep the license with it. If you charge for a copy, or distribute a changed version, do it under your own name and logo and not under the Forge name (see below)."),

		head("The name and the logo"),
		txt("The names \"Forge\" and \"EmberForge Labs\" and the Forge logo (the angular F with an anvil) identify the official project. The MIT License covers the code only; it does not give you rights to these names or to the logo."),
		txt("You are welcome to:"),
		bul("Write about Forge and refer to it by name, in reviews, tutorials, videos, articles and compatibility notes (for example \"opens .forge files\" or \"made with Forge\")."),
		bul("Say that your project is \"based on Forge\" and link to the official repository."),
		bul("Share the official, unmodified installer, as described above."),
		txt("Please do not, without written permission:"),
		bul("Give a modified version the name Forge, or a name or logo that can be mistaken for it."),
		bul("Use the Forge logo or the EmberForge Labs name as the icon or the name of your own app."),
		bul("Suggest that a modified version, or anything else, is made, approved or supported by the official project when it is not."),
		bul("Present a plugin as made, approved or supported by the official project, or use the Forge logo or the EmberForge Labs name as a plugin's own icon or name, when it is not."),
		txt("A modified version should carry its own name and logo and say plainly that it is based on Forge by " + licenseHolder + " (EmberForge Labs)."),

		head("Contributions"),
		txt("If you contribute code, documentation or other material to the official repository, it is licensed under the same MIT License as the rest of Forge. You keep the copyright in your own work, and contributors are credited as \"Forge contributors\"."),

		head("Other people's software"),
		txt("Forge includes a font, libraries and icons made by others, each under its own license. They are listed under Open-Source Notices."),

		head("No warranty"),
		txt("Forge is provided \"as is\", without warranty of any kind, as the MIT License says."),

		head("Permissions and questions"),
		txt("To ask for permission to use the name or logo in a way not listed here, write to " + contactEmail + ". The official project is at " + githubURL + " (GitHub: RajpartapSR)."),
	}
}

func (a *App) drawLicense(cx, cy, cw, ch float32) {
	a.drawDoc(cx, cy, cw, ch, "License & Branding", licenseSub, licenseBrandBlocks(), true)
}

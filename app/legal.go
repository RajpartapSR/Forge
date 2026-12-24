package app

import (
	"strings"

	"forge/assets"
)

const legalDates = "Effective October 9, 2026  ·  Last updated November 24, 2026"

// licenseBlocks turns a license file into small-print paragraphs.
func licenseBlocks(name string) []blk {
	b, err := assets.FS.ReadFile("licenses/" + name)
	if err != nil {
		return nil
	}
	var out []blk
	for _, p := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" || strings.Trim(p, "-= \n") == "" {
			continue
		}
		out = append(out, small(strings.Join(strings.Fields(p), " ")))
	}
	return out
}

func (a *App) drawPrivacy(cx, cy, cw, ch float32) {
	a.drawDoc(cx, cy, cw, ch, "Privacy Policy", legalDates, privacyBlocks, true)
}

func (a *App) drawTerms(cx, cy, cw, ch float32) {
	a.drawDoc(cx, cy, cw, ch, "Terms of Use", legalDates, termsBlocks, true)
}

// noticeBlocks lists the open-source licenses (shown in the app and in the installer).
func noticeBlocks() []blk {
	blocks := []blk{
		intro("Forge is built with the following open-source software and fonts. Their licenses are reproduced below."),
		head("Inter typeface"),
		txt("Copyright (c) 2016 The Inter Project Authors (https://github.com/rsms/inter). Used under the SIL Open Font License, Version 1.1."),
	}
	blocks = append(blocks, licenseBlocks("inter-ofl.txt")...)
	blocks = append(blocks,
		head("Go, golang.org/x/image and golang.org/x/text"),
		txt("Copyright 2009 The Go Authors. The Go runtime and standard library, and the x/image and x/text packages that Forge uses for text and vector drawing, are used under the BSD 3-Clause license."),
	)
	blocks = append(blocks, licenseBlocks("go-bsd.txt")...)
	blocks = append(blocks,
		head("Material Design icons"),
		txt("Several interface icons are based on Material Design icons, Copyright Google LLC, used under the Apache License, Version 2.0."),
	)
	blocks = append(blocks, licenseBlocks("material-apache.txt")...)
	return blocks
}

func (a *App) drawNotices(cx, cy, cw, ch float32) {
	a.drawDoc(cx, cy, cw, ch, "Open-Source Notices", "Software and fonts that Forge is built with", noticeBlocks(), true)
}

var privacyBlocks = []blk{
	head("At a glance"),
	bul("Forge works on your computer. It has no accounts, no analytics and no tracking."),
	bul("If Forge has a problem, it writes a crash report on your computer only (Help > Crash Reports). Nothing is ever sent anywhere unless you choose to write to the author yourself."),
	bul("Forge does not connect to the internet. It never sends, uploads or downloads anything, and this version contains no networking code."),
	bul("Your models stay on your computer. Forge only opens files you choose or drop onto it."),
	bul("Plugins are optional add-ons made by other people. A data-only plugin cannot connect to anything. A program plugin is a separate program that runs with your Windows rights, so what it does with your model is up to it. Forge asks before turning one on."),
	bul("Forge is made by one independent developer under the name EmberForge Labs. It is a solo project, not a company with a data team."),
	bul("Your work is autosaved in a Forge folder on your PC. Delete All erases it, including any reference pictures, and you can delete the folder yourself at any time."),

	head("1. Introduction"),
	txt("Forge is an independent, open-source tool designed to help users work with compatible models, objects, assets, and other supported files. It is designed, built and supported by one developer, working under the name EmberForge Labs."),
	txt("This Privacy Policy explains how Forge handles information when you download, install, or use the software. Our goal is to minimize unnecessary data collection, make the software's behavior understandable, and give users greater visibility into how the tool operates."),

	head("2. Information We Collect"),
	txt("The core Forge application is designed to operate locally on your device. You do not need to create an account or provide personal information to use it."),
	txt("Forge does not intentionally collect or transmit your personal information. If a future version adds a feature or external service that requires it, that behavior will be disclosed."),
	txt("Depending on how you obtain or use Forge, other services may process limited technical information. For example:"),
	bul("Downloads: The hosting platform may process technical information associated with downloading files."),
	bul("Repository activity: If you open an issue, submit a pull request, or participate in discussions, the hosting platform may associate your activity with your account."),
	bul("External services: Third-party services used to distribute, update, or support Forge may process information according to their own policies."),
	txt("These activities are governed by the relevant service providers' policies and are not controlled by Forge itself."),

	head("3. Local File Processing"),
	txt("Forge accesses files that you explicitly select, import, open, drop onto the window, or modify. Depending on the features available, these may include model files, object definitions, and other supported resources."),
	txt("Files processed locally by Forge are not uploaded to EmberForge Labs or anyone else. File operations take place on your device."),
	txt("Forge reads these kinds of model file: .xml scenes, .obj, .stl, .ply, .off, .glb and .gltf meshes, and its own .forge projects. It saves .xml scenes, the mesh formats above and .forge projects, only where you choose. A .forge project is an ordinary file that you save where you choose; it holds the whole state of one model (vertices, faces, texture maps, parts, snapshots, animation and reference pictures) so that you can reopen it exactly as you left it. It is never created or sent anywhere by Forge on its own."),
	txt("Before a very large model is imported, Forge reads the file on your computer to count its vertices and faces and estimates whether the model may make Forge slow. If it may, a short notice lets you continue or go back. The count is made in memory, is not stored and is not sent anywhere."),
	txt("You remain responsible for the files you choose to open, modify, export, or share."),

	head("4. Personal Information"),
	txt("Forge's core functionality does not require sensitive personal information."),
	txt("You should avoid including personal information in exported files, bug reports, screenshots, issue submissions, or community posts unless it is necessary and you are comfortable sharing it."),
	txt("If you voluntarily contact the developer, submit a bug report, or participate in the community, the information you provide may be used to respond to your request, investigate reported problems, or maintain the project."),
	txt("Please do not submit passwords, authentication tokens, financial information, or other sensitive information through public project channels."),

	head("5. Analytics and Tracking"),
	txt("Forge aims to minimize unnecessary tracking. This version contains no analytics, telemetry or advertising and does not monitor your activity. Forge does keep crash reports, but only on your computer: they are never transmitted (see sections 6 and 7)."),
	txt("If future versions introduce analytics, telemetry, online crash reporting, or similar features, the relevant information collection and purposes will be disclosed before or when those features are used, as required by applicable law. Where appropriate, users will be given controls to disable optional data collection."),
	txt("The hosting platform or website used to distribute Forge may independently collect usage statistics or technical information."),

	head("6. Network Connections"),
	txt("Forge's file-editing functionality operates entirely locally. This version does not check for updates, download anything, or send information over the network."),
	txt("Forge itself does not connect to the internet at any time. The only times an outside address is opened are when you click a contact link in About Us or in Report a problem on Home (Reddit, the Discord Server and the GitHub repository open in your default browser, and Email opens a new message in your mail app; before a website opens, Forge tells you it is an external site and waits for you to choose Continue or Cancel), and when you choose Send to Dev through Email on a crash report (which asks first in the same way). Windows and that app handle the request, not Forge, and it is subject to that service's own privacy practices."),
	txt("Forge also asks Windows to open the Forge folder or a saved file in File Explorer when you choose Open data folder or Show in folder, and it may show a normal Windows notification, for example when a file is saved. These stay on your computer. Forge reads your Windows light, dark and high-contrast settings so it can match them."),
	txt("Plugins do not change the above: Forge itself still does not connect to the internet. Plugins are separate from Forge. A data-only plugin is only data and cannot connect to anything. A program plugin is a separate program that you choose to turn on. Forge starts it only when you use one of its commands or file types, and it runs with the same rights as your Windows account. Forge does not control what it does, and it may connect to the internet or read and change your files. When you use one of its commands or file types, Forge gives it your model, the part you selected, or the file you chose, together with any numbers you typed, and nothing at other times. What a plugin does with that is governed by its author's own terms and privacy practices, not by this policy."),
	txt("Send to Dev through Email, in Crash Reports, is your choice each time. Forge does not send the report. It asks Windows to open Gmail's compose page in your default browser with a draft already written: it is addressed to the contact email and holds the short summary of the report (the time, the screen, the plain description, the Forge version and the reference code). You can edit or discard the draft, and nothing leaves your computer until you press Send in your browser. Gmail's own privacy practices then apply."),
	txt("If a later version adds an optional online feature, such as an update check, the feature will explain its purpose and identify any information transmitted when reasonably necessary."),

	head("7. Storage and Retention"),
	txt("Forge creates and modifies files on your device as part of its normal operation:"),
	bul("Autosave: your current vertices and faces, their texture maps (UVs), any pictures attached to them (for example from an imported model) and the named parts you made, and the snapshots you saved (including the automatic ones). They are kept in the Forge folder inside your Windows AppData folder (%APPDATA%\\Forge) so your work is there the next time you open the app. If Windows does not provide that folder, Forge uses your temporary folder instead."),
	bul("Reference pictures: when you add one, Forge keeps a copy of it in the same folder, with a small file that records where you placed it."),
	bul("Settings: a small settings file in the same folder, recording whether you accepted these terms, the full path of the last folder you used, your choice about showing Recent models and, if you turned it on, the full paths of the last few model files you opened or exported together with their vertex and face counts, the time you last opened them and a small line drawing of each shape kept in a \"recent\" folder (you can clear them at any time, and turning the feature off removes them; the files themselves are not copied), the color theme, the accent color you picked, the width you gave the Properties panel, any keyboard shortcuts you changed, the watermark text you chose for exported files, and the vertex and face naming that Forge picked up from the last scene file you imported."),
	bul("Crash reports: when Forge recovers from a problem, it writes a short text file to a crashes folder inside the Forge folder. It holds the date and time (to the second), the screen you were on, the kind of problem, a short reference code, the Forge version and a short error note with any file locations removed. It never holds your model, your file names or the contents of your files. A small marker file in the same folder lets Forge notice, the next time it starts, that it was closed unexpectedly. Reports stay on your computer until you delete them (Delete or Delete all in Crash Reports), up to the latest 200, and Delete All on the mesh does not remove them. Save report writes a copy wherever you choose in the Save window."),
	bul("Recovery copies: if a saved file cannot be read when Forge starts, it is set aside with a .bad ending instead of being overwritten. Delete All removes these too."),
	bul("Plugins: plugins you add are kept in a plugins folder inside the Forge folder. The settings record which plugins you turned on or off and, for each program plugin, your approval together with a fingerprint of its files, so a changed plugin must be approved again. This information stays on your computer. Delete All does not remove plugins or these settings; delete a plugin on the Plugins page, or delete the Forge folder, to remove them. If a program plugin fails three times in a row, the crash report names the plugin, its version and the command that failed. It never holds your model."),
	bul("Exported files: saved wherever you choose in the Save window. This includes .forge projects, which Forge saves only when you choose Save Forge Project."),
	txt("Delete All erases the autosaved mesh, snapshots, texture maps, pictures, parts and reference pictures, and clears the remembered naming. It keeps only the settings that are not about your model (accepted terms, color theme, accent color, Properties panel width, watermark, last folder, the Recent models list and your keyboard shortcuts, and your plugins with their settings). Undo can bring the mesh back until you close Forge, but not the reference pictures. You can also delete the Forge folder at any time, which removes everything, settings included. Files you open or modify remain under your control and are stored according to your device's file system and your chosen save locations."),
	txt("The installer (Forge-Setup.exe) works for your own Windows account only and needs no administrator rights. It copies Forge.exe and Uninstall.exe into the folder you choose, adds the Start menu and desktop shortcuts you select, and adds one entry for Forge to Windows' list of installed apps. Setup also adds, for your own Windows account only (under HKEY_CURRENT_USER\\Software\\Classes), an Import with Forge item in the right-click menu of .xml and .obj files (on Windows 11 it is under Show more options), Forge in the Open with list for those files, and the .forge file type (Forge Project) so that a double-click opens it in Forge. It does not change which program normally opens .xml or .obj files. It adds no other entries. Uninstalling removes all of these, including the Explorer entries, and, only if you tick the box, your saved project data too."),
	txt("When Uninstall finishes, a short Windows command (cmd.exe) deletes the uninstaller after it closes. It waits about three seconds using a ping to 127.0.0.1, which is your own computer, so nothing is sent over any network. If a silent install or uninstall (/S) fails, a short log with the time and the error message is written to your temporary folder as forge-setup.log."),
	txt("The developer does not maintain a central database of users' locally processed assets. Information voluntarily submitted through project-managed services may be retained for as long as reasonably necessary to respond to requests, maintain project discussions, resolve issues, or satisfy applicable legal obligations. Information held by third-party hosting providers is subject to their own retention practices."),

	head("8. Sharing of Information"),
	txt("Forge does not sell personal information. EmberForge Labs does not intentionally share users' locally processed files or personal information with third parties through the application."),
	txt("Information may nevertheless be disclosed when:"),
	bul("You choose to publish it publicly."),
	bul("You use a third-party service that processes it independently."),
	bul("Disclosure is required by applicable law or a valid legal process."),
	bul("Disclosure is reasonably necessary to address security incidents, abuse, or unlawful activity, where permitted by law."),
	txt("This section does not override the privacy practices of external platforms or services."),

	head("9. Security"),
	txt("Reasonable measures are taken to protect any personal information that EmberForge Labs receives directly. However, no software, storage system, or method of electronic transmission can be guaranteed to be completely secure."),
	txt("Because Forge is open source, users and independent contributors may inspect its source code to better understand how it operates. Open-source availability does not, by itself, guarantee that every release or third-party build is safe."),
	txt("For your protection, download Forge from the official project repository or another distribution channel explicitly identified by the maintainer, and review community modifications carefully before installing or running them."),

	head("10. Third-Party Services and Websites"),
	txt("Forge may link to external websites, repositories, documentation, or community platforms. These services operate independently and may collect information according to their own privacy policies."),
	txt("The developer is not responsible for the independent privacy practices of third-party services. Please review the relevant policies before providing personal information to those services."),

	head("11. Children's Privacy"),
	txt("Forge is not designed to collect personal information from children, and the application does not require a user to provide personal information to edit supported files."),
	txt("If future features introduce accounts, online services, or personal information collection, additional safeguards will be put in place as required by the users, jurisdictions, and applicable laws involved."),

	head("12. Your Privacy Rights"),
	txt("Depending on your location and applicable law, you may have rights concerning personal information associated with you. These rights may include requesting access to personal information, seeking correction or deletion, withdrawing consent where processing relies on consent, or raising a privacy complaint."),
	txt("Where the developer directly holds personal information and applicable law provides such rights, you may contact the project maintainer to submit a request. Requests concerning information held by an independent hosting platform or other third-party service may need to be directed to that provider."),

	head("13. International Users"),
	txt("Forge may be downloaded and used by people in different countries. EmberForge Labs' location, the hosting platform's location, and the locations of third-party service providers may differ."),
	txt("Where personal information is processed through external services, international data handling may be governed by applicable laws and the relevant service providers' practices. Nothing in this policy is intended to exclude privacy rights or protections that apply to you under mandatory local law."),

	head("14. Changes to This Privacy Policy"),
	txt("This Privacy Policy may be updated when Forge's functionality, data practices, or applicable legal requirements change. The latest version will be published through the official project website or repository, where available."),
	txt("The \"Last Updated\" date identifies the most recent revision. Material changes to data collection practices will be clearly communicated where required by applicable law."),

	head("15. Contact"),
	txt("For privacy-related questions, requests, or concerns, contact the project maintainer through the official Forge repository or the channels listed in About Us:"),
	bul("Reddit: u/RajpartapWorks"),
	bul("Discord Server: Official Discord Server of EmberForge Labs (https://discord.gg/tN8kGtZNnc)"),
	bul("Email: rajpartapdev@gmail.com"),
	txt("When submitting a privacy request, provide enough information to identify the issue without unnecessarily disclosing additional personal information."),

	head("16. Our Privacy Commitment"),
	txt("Forge is intended to be a community tool that gives users greater control over their creative and technical work. We believe users should be able to understand what software does with their files and information."),
	txt("Our goal is to keep the core application transparent, minimize unnecessary data collection, and disclose any features that materially change how information is handled."),
}

var termsBlocks = []blk{
	head("In short"),
	bul("Forge is free to use, for any purpose, and you are welcome to study and contribute to its source code under the MIT License."),
	bul("You are responsible for the files you open and the content you make, and for having the rights to use them."),
	bul("Forge is provided as is. Keep backups of your original files."),
	bul("Forge is a solo project by EmberForge Labs. Support and updates are given as time allows."),
	bul("Forge does not connect to the internet. Crash reports stay on your computer unless you choose to send one yourself."),
	bul("Using Forge means you agree to these terms and to the Privacy Policy."),

	head("1. Introduction"),
	txt("Forge is an independent, community-oriented software tool designed to help users inspect, modify, create, and manage models, objects, assets, and other supported files. It is developed with an emphasis on accessibility, community collaboration, and open-source development. It is a solo project: Forge is designed, built and supported by one independent developer, working under the name EmberForge Labs. EmberForge Labs is the name under which one individual developer, Rajpartap Singh Randhawa, publishes Forge. The name and its mark identify the developer; they are not a claim of a larger company, and they do not change the open-source license."),
	txt("By downloading, installing, accessing, or using Forge, you agree to these Terms of Use. If you do not agree with these terms, you should discontinue using the software."),
	txt("For the purposes of these terms, \"Forge,\" \"the Software,\" and \"the Project\" refer to the Forge application, its source code, official releases, documentation, and associated project resources, unless otherwise specified."),

	head("2. Open-Source Software"),
	txt("Forge is intended to be made available to the public with its source code. The source code is distributed under the MIT License, Copyright (c) 2026 Rajpartap Singh Randhawa, trading as EmberForge Labs. The full text is in the LICENSE file of the official repository and in License & Branding in About Us."),
	txt("Your rights to use, study, modify, redistribute, and contribute to the source code are governed by that license. These Terms of Use do not override or restrict rights expressly granted to you under the applicable open-source license."),
	txt("Additional components, dependencies, fonts, or third-party libraries may be subject to their own licenses and conditions (see Open-Source Notices in About Us). Users are responsible for reviewing and complying with the licenses applicable to the components they use or redistribute."),
	txt("The MIT License covers the code. It does not grant rights to the names Forge and EmberForge Labs or to the Forge logo; how they may be used is explained in License & Branding in About Us."),

	head("3. Permitted Use"),
	txt("You may use Forge for lawful purposes, including:"),
	bul("Inspecting and modifying compatible models and objects."),
	bul("Creating custom assets, modifications, and community projects."),
	bul("Experimenting with supported file formats and resources (.xml, .obj, .stl, .ply, .off, .glb, .gltf and Forge's own .forge project files)."),
	bul("Learning about 3D models, assets, and related technical systems."),
	bul("Developing and sharing modifications, subject to applicable laws and third-party rights."),
	bul("Studying, modifying, and contributing to the source code under its applicable license."),
	txt("You are responsible for ensuring that your activities comply with applicable laws, relevant software licenses, and the rules of any platform or service involved."),

	head("4. Prohibited Use"),
	txt("You must not use Forge to:"),
	bul("Engage in unlawful activities or violate the rights of others."),
	bul("Distribute malware or intentionally harmful software through Forge-related packages or contributions."),
	bul("Misrepresent modified files as official content created or endorsed by the original creator or publisher."),
	bul("Circumvent technical protections for unlawful purposes."),
	bul("Distribute copyrighted material without the necessary authorization."),
	bul("Facilitate fraud, unauthorized access, or other malicious activities."),
	txt("Nothing in these terms prohibits lawful reverse engineering, interoperability activities, or other conduct protected by applicable law."),

	head("5. User-Generated Content and Modifications"),
	txt("Forge allows you to create, edit, import, export, and distribute modified assets and other content."),
	txt("Forge claims no rights in what you create or export with it, and puts no license, fee or credit requirement on it."),
	txt("You retain whatever rights you hold in your original contributions and independently created content, subject to applicable law and any licenses you choose to apply. You are responsible for ensuring that you have the necessary rights or permissions to use and distribute any third-party content incorporated into your work."),
	txt("The fact that an asset can be opened or modified using Forge does not mean that the asset is free from copyright, licensing, or other restrictions. Forge does not grant you ownership of third-party assets, trademarks, models, textures, animations, or other protected materials."),

	head("6. Intellectual Property and Third-Party Content"),
	txt("Forge is an independent community project. Unless explicitly stated otherwise, Forge is not affiliated with, endorsed by, sponsored by, or officially associated with any developer, publisher, or other third-party rights holder."),
	txt("All third-party trademarks, product titles, character names, and other protected identifiers remain the property of their respective owners. References to supported software or file formats are provided solely to identify compatibility or intended functionality."),
	txt("Users must respect the intellectual property rights of third parties when using or distributing content through Forge. Nothing in these terms prevents users from exercising rights they have under applicable law."),

	head("7. Software Availability and Updates"),
	txt("Forge is provided as an open-source project and may be updated, modified, discontinued, or replaced over time. EmberForge Labs may introduce new features, remove existing features, change compatibility, or discontinue official builds."),
	txt("There is no guarantee that Forge will support every software version, file format, operating system, model, or third-party tool. Users are responsible for maintaining appropriate backups before updating the software or modifying important files."),
	txt("Large models can make any software slow; Forge warns you before importing one that is likely to, but you decide whether to continue. EmberForge Labs is not obligated to provide updates, technical support, or continued maintenance unless expressly agreed otherwise."),

	head("8. Disclaimer of Warranty"),
	txt("Forge is provided \"AS IS\" and, to the extent permitted by applicable law, without warranties of any kind. This includes, without limitation, implied warranties of merchantability, fitness for a particular purpose, non-infringement, availability, and compatibility."),
	txt("The developer does not guarantee that Forge will operate without errors, interruptions, corrupted exports, compatibility problems, or other defects. Software used to modify assets may behave unpredictably, and certain modifications may make files unusable or incompatible with the intended software."),
	txt("You should maintain backups of original files and verify modified files before using them in important projects. Nothing in this section excludes warranties or rights that cannot legally be excluded."),

	head("9. Limitation of Liability"),
	txt("To the maximum extent permitted by applicable law, EmberForge Labs and contributors shall not be liable for indirect, incidental, special, consequential, or exemplary damages arising from the use of, inability to use, or distribution of Forge. This may include loss of data, damaged files, loss of progress, compatibility problems, or interruption of other software."),
	txt("Nothing in these terms excludes liability where such exclusion is prohibited by applicable law, including liability that cannot lawfully be limited or excluded."),

	head("10. Community Contributions"),
	txt("If you contribute code, documentation, bug reports, or other materials to the official Forge repository, you are responsible for ensuring that you have the right to submit those materials."),
	txt("Unless a separate contributor agreement or repository policy states otherwise, contributions are licensed under the MIT License, on the same terms as the rest of Forge, and you keep the copyright in your own work. Contributors must not knowingly submit malicious code, unlawfully copied material, or content that violates the rights of others."),
	txt("Submitting a contribution does not automatically transfer ownership of your work to the project maintainer."),

	head("11. Third-Party Software and Plugins"),
	txt("Forge may depend on or interact with third-party software, libraries, files, or external services. Such components may be governed by separate terms, licenses, and privacy policies."),
	txt("The developer does not control third-party products or guarantee their continued availability, security, or compatibility. Users are responsible for reviewing any applicable third-party terms."),
	txt("Plugins are made by other people, not by EmberForge Labs. EmberForge Labs does not review, endorse or support them. A program plugin runs with the same rights as your Windows account and can do whatever you can do on your computer. Turn on only plugins you trust. You are responsible for the plugins you install and for what they do. Section 9 (Limitation of Liability) applies to loss or damage caused by a plugin. Nothing in these terms limits any right you have under applicable law."),

	head("12. Privacy and Crash Reports"),
	txt("The handling of personal information associated with Forge is described in the Forge Privacy Policy. Please review it to understand what information, if any, is collected, how it is used, and what choices are available to you."),
	txt("Forge does not connect to the internet. When it recovers from a problem it writes a crash report on your computer only. You decide whether to keep it, save it as a file or write to EmberForge Labs about it; Send to Dev through Email asks you first, then opens a draft in your email app that you can edit or discard, and nothing is sent until you press Send there. EmberForge Labs is not obliged to answer or to fix any particular problem. Reports marked as tests were made on purpose and should not be sent."),

	head("13. Changes to These Terms"),
	txt("These Terms of Use may be updated to reflect changes to Forge, its features, applicable requirements, or project practices. Updated terms will be published through the official project website or repository, where available, and the \"Last Updated\" date will be revised when changes are made."),
	txt("Your continued use of Forge after an update does not eliminate any consent or notice requirements imposed by applicable law."),

	head("14. Termination of Use"),
	txt("You may stop using Forge at any time. The developer may discontinue official releases, community services, or access to project-managed resources where reasonably necessary."),
	txt("Nothing in this section revokes rights already granted to you under an applicable open-source license."),

	head("15. Governing Law"),
	txt("These terms are subject to applicable law. Any determination of governing law or jurisdiction must be consistent with mandatory legal requirements applicable to the parties."),
	txt("If any provision of these terms is found to be unenforceable, the remaining provisions will continue to apply to the extent permitted by law."),

	head("16. Contact"),
	txt("For questions, bug reports, or concerns relating to these terms, contact the project maintainer through the official Forge repository or the channels listed in About Us:"),
	bul("Reddit: u/RajpartapWorks"),
	bul("Discord Server: Official Discord Server of EmberForge Labs (https://discord.gg/tN8kGtZNnc)"),
	bul("Email: rajpartapdev@gmail.com"),
	intro("Use Forge responsibly and respect the work of others."),
}

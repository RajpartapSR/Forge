package app

import "image"

// How to reach the author. One list serves both places that show it: the About Us page and the Report a problem
// window on Home.

const (
	contactEmail   = "rajpartapdev@gmail.com"
	contactDiscord = "Official Discord Server of EmberForge Labs"
	discordTitle   = "Discord Server"
	discordURL     = "https://discord.gg/tN8kGtZNnc"
	contactReddit  = "u/RajpartapWorks"
	githubTitle    = "GitHub Repository"
	githubURL      = "https://github.com/RajpartapSR/Forge"
	githubShort    = "View Project on Github."
)

type contactRow struct {
	id, name, value, action string
	icon                    *image.RGBA
	do                      func()
}

// openExternal opens a web address in the default browser, but only after the user has been told that it leaves Forge
// (a link to an external website), shown which site it is by its icon, and pressed Continue. Cancel goes back with
// nothing opened. Every link in Forge goes through here.
func (a *App) openExternal(url, site string, icon *image.RGBA) {
	a.openExternalThen(url, site, icon, nil)
}

// openExternalThen is openExternal that also runs after (if not nil) once the link has been opened.
func (a *App) openExternalThen(url, site string, icon *image.RGBA, after func()) {
	a.dlg = &Dialog{
		Icon: IconOpen, Image: icon, Title: "Open an external website?",
		Message: "This opens a link to an external website (" + site + ") in your default browser. Press Continue to open it, or Cancel to go back.",
		Primary: "Continue", Secondary: "Cancel",
		OnPrimary: func() {
			a.Host.OpenURL(url)
			if after != nil {
				after()
			}
		},
	}
}

// openMail asks before opening a new email to the author in the mail app.
func (a *App) openMail() {
	a.dlg = &Dialog{
		Icon: IconOpen, Image: a.A.Gmail, Title: "Open your email app?",
		Message: "This opens a new email addressed to " + contactEmail + " in your default email app. Nothing is sent until you press Send there. Press Continue to open it, or Cancel to go back.",
		Primary: "Continue", Secondary: "Cancel",
		OnPrimary: func() { a.Host.OpenURL("mailto:" + contactEmail) },
	}
}

func (a *App) openDiscord() { a.openExternal(discordURL, "discord.gg", a.A.Discord) }

// githubIcon is the GitHub mark in the color that shows on the current theme.
func (a *App) githubIcon() *image.RGBA {
	if a.UI.Th.Dark {
		return a.A.GitHubLight
	}
	return a.A.GitHub
}

// openGitHub asks before opening the project's repository, like every other link.
func (a *App) openGitHub() { a.openExternal(githubURL, "github.com", a.githubIcon()) }

// contactRows are the ways to get in touch. About Us (about true) lists Reddit, the Discord server, the GitHub
// repository and e-mail; Report a problem lists only the repository and e-mail (Help & Community has its own row for
// the Discord server).
func (a *App) contactRows(idPrefix string, about bool) []contactRow {
	var rows []contactRow
	if about {
		rows = append(rows,
			contactRow{idPrefix + "reddit", "Reddit", contactReddit, "Open", a.A.Reddit, func() { a.openExternal(redditURL, "reddit.com", a.A.Reddit) }},
			contactRow{idPrefix + "discord", discordTitle, contactDiscord, "Join", a.A.Discord, a.openDiscord})
	}
	rows = append(rows, contactRow{idPrefix + "github", githubTitle, githubShort, "Open", a.githubIcon(), a.openGitHub})
	return append(rows, contactRow{idPrefix + "mail", "Email", contactEmail, "Send", a.A.Gmail, a.openMail})
}

// drawContactRows draws the rows (each rowH high) starting at (x, y) across w and returns their height.
func (a *App) drawContactRows(idPrefix string, x, y, w, rowH float32, about bool) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	rows := a.contactRows(idPrefix, about)
	for i, ct := range rows {
		ry := y + float32(i)*rowH
		isz := minf(u.dp(40), rowH-u.dp(8))
		c.DrawImage(ct.icon, image.Rect(round(x), round(ry+(rowH-isz)/2), round(x+isz), round(ry+(rowH+isz)/2)))
		f1, f2 := u.F(6, 15), u.F(4, 13.5)
		tx := x + isz + u.dp(14)
		bw := u.dp(84)
		tw := w - (tx - x) - bw - u.dp(10)
		lines := u.Lines(f2, ct.value, tw)
		if len(lines) > 2 {
			lines = lines[:2]
		}
		lh := f2.Ascent + f2.Descent
		tot := f1.Ascent + f1.Descent + lh*float32(len(lines))
		u.Text(f1, ct.name, tx, ry+(rowH-tot)/2+f1.Ascent, th.Text)
		for j, ln := range lines {
			u.Text(f2, ln, tx, ry+(rowH-tot)/2+f1.Ascent+f1.Descent+lh*float32(j)+f2.Ascent, th.Muted)
		}
		if u.Button(ct.id, x+w-bw, ry+(rowH-u.dp(38))/2, bw, u.dp(38), ct.action, BtnTonal, nil, true) {
			ct.do()
		}
	}
	return float32(len(rows)) * rowH
}

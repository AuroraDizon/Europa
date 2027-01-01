<p align="center"><img src="docs/screenshots/logo.png" width="180" alt="Europa's logo: a silver music note before an icy blue and violet moon, in a polished silver ring with a glowing pearl on it"></p>

# Europa

**A music player shaped like Jupiter's icy moon, and a server for your own music.** The real Europa turns in the middle of the screen, made from NASA's photographs, and your song travels round it on a ring. Your music stays on your own computer, and your phone can play it from anywhere. For Windows, Linux and Android. Free, no ads, no Europa account.

Europa is part of the [Nox Requiem solar system](https://nox-requiem.github.io) of apps, next to [Sol Light](https://github.com/AuroraDizon/SolLight), the sun.

> **Public beta.** Europa works, but it's new. Expect rough edges, and please [report what you find](#reporting-problems).

![Europa turning in the middle with the song on a ring round it, and the music library beside it](docs/screenshots/library.jpg)

**[Download the newest version](https://github.com/Nox-Requiem/Europa/releases/latest)**

## What it can do

- **Play your files:** FLAC, MP3, WAV, OGG, Opus, M4A/AAC, Apple Lossless, WMA, AIFF and more, in track order. Playlists, queue, shuffle, loop, and a ten-band equalizer. Edit titles, artists, covers and whole tracklists.
- **Your music on your phone:** the Android app plays from your computer, goes on with the screen off, and can keep songs for when there's no connection. It has a home screen widget too.
- **One library, every computer:** run Europa on a server, and play its music in Europa's window on your PC. Your own songs, friends, videos and podcasts stay yours, and switching takes one press.
- **CDs:** copy a CD to FLAC, WAV or MP3 with names and cover filled in, and burn music CDs that play in any CD player.
- **Friends:** profiles with pictures and banners, shared playlists, and listening or watching together. The computers talk straight to each other.
- **Music videos, podcasts, audiobooks and radio,** each with a place of its own.
- **Hide pictures:** show the Europa logo instead of covers and other pictures, if you'd rather.
- **Volume boost:** up to twice as loud as the file, with a limiter against crackling, for quiet songs and audiobooks.
- **ListenBrainz and Last.fm:** what you play on any device can be added to your profile. ListenBrainz is free. Both are off until you connect them.

| | |
|---|---|
| ![A friend's profile while both hear the same song](docs/screenshots/together.jpg) | ![Album covers beside the moon](docs/screenshots/albums.jpg) |
| **Listen together,** beside a friend's profile. | **Albums, artists and playlists,** in track order. |
| ![A video playing where the moon was](docs/screenshots/videos.jpg) | ![An audiobook with its chapters](docs/screenshots/books.jpg) |
| **Music videos** from YouTube, in playlists of your own. | **Audiobooks** and podcasts remember where you stopped. |

![The same moon in six colors](docs/screenshots/moons.jpg)

![Three phones with albums, the moon and a playlist](docs/screenshots/phones.jpg)

## Start

**Windows 10 or 11:** open `Europa.exe` and choose your music folder. Windows may warn about an unknown publisher, because Europa isn't signed with a paid certificate: choose *More info*, then *Run anyway*. If Windows names a virus instead, don't open the file, and [tell us](#reporting-problems).

**Linux:** `chmod +x europa-linux && ./europa-linux`. It uses Brave, Chrome, Chromium or Edge for its window. Extras, only if you want them: `ffmpeg` (WMA, Apple Lossless and burning other kinds than FLAC, WAV and AIFF), `wodim` (burning), `lame` (copying to MP3). To use a CD drive your account must be in the group `cdrom`.

**Android 8 or newer:** install `Europa.apk`.

## Fixing names and covers

Press ••• next to a song and choose **Edit song and file name**, or **Edit** on an album's page for all its songs at once, with their order. In MP3 and FLAC files the changes are written into the file itself: Europa writes a new copy beside it, checks that the sound is the same to the last byte, and only then puts it in place. For other kinds, Europa remembers the changes.

## Listen on your phone

1. In Europa on the computer, open **Phone** and turn sharing on. If Windows asks about the network, choose *Allow*.
2. For your own phone, press **Make a code for my device**, then **Scan the code** in the app, and point the phone at the picture. For family and guests, use **Make a code for someone else**. You can also type the address and the code. A code works once, for ten minutes. Without the app, the phone's own camera opens your music in the browser.

This also works for a server your window is connected to: **Phone** then makes codes for that one. On a server without a window, `--pair-own` shows the picture for your own devices in the terminal, and `--pair` the one for someone else.

At home that's all. From anywhere else, install [Tailscale](https://tailscale.com) on the computer and the phone with the same account, and use the address marked "anywhere".

The computer has to be on and awake. **The connection isn't encrypted by Europa itself.** Tailscale encrypts it; don't open Europa's port to the internet directly.

## Music videos

Open **Videos** and paste a YouTube link. When [Brave](https://brave.com) is installed, Europa draws its window with it, and Brave's own shield then works on the videos too; another browser can be chosen in Settings. Some owners only allow their video on YouTube itself; Europa then offers to open it there. On Android, videos open in the YouTube app or the browser.

A YouTube playlist can be brought in with **Import a playlist** (public or unlisted ones, up to 200 videos), and be brought up to date later from its menu.

The loop button under a video loops it, or its whole playlist. Starting music closes the video.

## Europa on the phone alone

On Android, Europa also plays the songs that are already on the phone, without any computer: choose **On this phone** when you first open it, and allow it to see your music. They can stand in one queue with your computer's songs, have playlists and audiobooks of their own, and stay where they are. Podcasts, radio, videos and friends work on the phone alone as well: the app has the whole of Europa inside. Videos open in the YouTube app. ListenBrainz can be connected on the phone too, for the phone's own songs. CDs, Last.fm, importing YouTube playlists and listening together need Europa on a computer.

To have both, connect to Europa on a Windows or Linux computer under **More** › *Connect to a computer*. The buttons at the top of the Library then switch between **This phone** and **My computer**. They do the same for videos, podcasts, radio and friends, so a computer that's off never leaves the phone empty.

## The widget

On Android, Europa has a widget: the moon with what's playing, and buttons that work without opening the app. Add it from *More > Put Europa on the home screen*, or from your home screen's list of widgets. It can be made larger and smaller.

## Podcasts and audiobooks

Open **Podcasts** and type a name, or paste a podcast's address (its RSS feed, its own page, or its page at Apple Podcasts). Audiobooks are part of the Library, under **Books**: `.m4b` files, folders named "Audiobooks", and anything you mark as an audiobook in Settings or on an album's page.

## Friends

Each person runs their own Europa, and the two talk straight to each other. Everything friends exchange is sealed with a key only those two have.

1. Under **Friends**, press **Invite a friend** and send them the link. It works once, within a week.
2. They press **I got a link** and paste it.

The two computers need a way to each other. In one home that's there already. Otherwise you both need [Tailscale](https://tailscale.com), and having it isn't enough: open its [Machines page](https://login.tailscale.com/admin/machines), press ••• next to your computer, choose **Share**, and send your friend that link before Europa's. It's enough if one of you can reach the other, but to let friends hear *your* music, sharing has to be on in your Europa.

Press the two rings next to a friend to listen or watch **together**. Everyone can press play, pause and next. Videos come from YouTube for each of you; songs come from the one who plays them, only while they're on. Rooms work in the window on a computer; phones show friends and profiles.

**Share** on a playlist's page sends it to one friend, or puts it on your profile for all of them.

## Updates

Europa looks for a new version on GitHub, checks that it's signed by Nox Requiem, and puts it in place when you close Europa. Without a window it waits until nobody has listened for a while. The Android app gets its updates through your computer, and Android asks before it installs one. *Update by itself* in Settings switches this off.

## Running Europa as a server

On a Linux computer without a screen:

```sh
./europa-linux --server --music /srv/music     # shares on port 47960; --port changes that
./europa-linux --pair                          # prints a code for someone else's phone or a browser
./europa-linux --pair-own                      # prints a code for your own phone or computer
```

To start it with the computer, put this in `~/.config/systemd/user/europa.service` (with your own places), then run `systemctl --user enable --now europa` and `sudo loginctl enable-linger $USER`:

```ini
[Unit]
Description=Europa music server
[Service]
ExecStart=%h/europa-linux --server --music /srv/music
Restart=on-failure
[Install]
WantedBy=default.target
```

On Windows, turn on *Start with Windows* in Settings. Other computers can open the same address in a browser.

### Europa on one computer, the music on another

With Europa installed on both, the window on one can play the music of the other: choose **Connect to another Europa** in Settings, and type the address and a code. The music library with its audiobooks, and the playlists, then come from there. The window's looks, the small player and the updates stay your own. No shared folders are needed. *Use this computer's music* in Settings switches to your own songs, and one press goes back again.

Make the code with `--pair-own`, or on a computer with a window under **Phone** › *Make a code for my device*, and paste the link it gives you. With a code for someone else, a computer can play everything and make playlists, and no more. CDs work with a computer's own music only.

### One home for all your devices

Your own devices can share one Europa, such as a server that's always on. After connecting, choose **Use it for everything** in Settings: your name, friends, podcasts, radio stations and videos then live there, and are the same on every computer and phone of yours. A phone does this by itself when it scans a code for your own devices.

- Only do this with a computer of your own. It has to make the code itself, and a name or friends that are already there are never replaced.
- The first computer brings its name and friends along, and your friends notice nothing. That computer keeps passing on what they send to its old address, so leave sharing on there for a while.
- Each device keeps a copy, so podcasts and radio also play while the home can't be reached. The friends list can then be looked at.
- Whoever has a code for your own devices can do everything there. A lost phone can be removed under **Phone** › *Connected devices*.

## Keeping what you play: ListenBrainz and Last.fm

Europa can add what you play to your profile at ListenBrainz, at Last.fm, or both. They work apart from each other. Without a connection, plays wait and are sent later.

**[ListenBrainz](https://listenbrainz.org)** is free and open, and the one to choose if you have neither. Make an account, copy your user token from [its settings page](https://listenbrainz.org/settings/), paste it under **ListenBrainz** in Europa's Settings, and press **Connect**. Profiles there are public. Treat the token like a password.

**Last.fm** needs a key of your own, and since December 1, 2026 only people with Last.fm Pro, which is paid, can make a new one. An older key still works: copy its two codes to Settings and press **Connect**. Accounts that are connected already stay connected.

Connect on the computer that has the music, and plays from your phone and your other computers are added too. Songs that are only on your phone are added through that computer when it's the phone's home (see [One home for all your devices](#one-home-for-all-your-devices)). Otherwise, connect ListenBrainz in the phone app for them, under **More**.

## What goes over the internet

Nothing, except: a CD's track lengths to [MusicBrainz](https://musicbrainz.org) to find its names (and the cover from the Cover Art Archive), what you play (artist, title, album, length and time) to [ListenBrainz](https://listenbrainz.org) or Last.fm if you connect them, and your ListenBrainz token to ListenBrainz only, what YouTube's player needs when you add or watch a video, a podcast's name to Apple's podcast list and a station's to [Radio Browser](https://www.radio-browser.info) when you search for one, a look at GitHub for new versions, and to your friends what your profile shows.

## Building from source

Go 1.27 or newer. In PowerShell set `$env:GOOS` and so on instead of writing them in front.

```sh
python tools/winres.py europa.ico 1.4.0
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o dist/Europa.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/europa-linux .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/europa-arm64 .
go test .
```

Android: see the top of `android/build.sh`. The app carries this same program for the phone's processor (`phone.go`), and starts it itself. The version is in `main.go`, `android/AndroidManifest.xml` and the `winres.py` line. `--pretend-cd folder` uses a folder of songs as if it were a CD drive.

Save (commit) the code before building a release, so that the programs carry a clean mark of what they were made from. For a release: `go run ./tools/signrelease -key update.key -version 1.4.0 -out dist Europa.exe europa-linux europa-arm64 Europa.apk`, and add the two files it writes. A fork puts its own project and public key in `update.go`.

## Reporting problems

[Open an issue](https://github.com/Nox-Requiem/Europa/issues), or say hello on the [Discord](https://discord.gg/v7X4qz9tAx). Say which version you have (at the bottom of Settings) and what happened. For a security problem, see [SECURITY.md](SECURITY.md).

## License and credits

MIT license. By Nox Requiem. The music in the pictures is made up. The video is [Big Buck Bunny](https://peach.blender.org) by the Blender Foundation, CC BY 3.0. The moon is made from NASA / JPL / USGS photographs. Europa isn't connected to YouTube, Last.fm, ListenBrainz or NASA. Pictures and fonts: [web/CREDITS.txt](web/CREDITS.txt), [web/fonts/LICENSES.txt](web/fonts/LICENSES.txt).

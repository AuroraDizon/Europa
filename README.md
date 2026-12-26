# Europa

A music player shaped like Jupiter's icy moon, and a server for your own music. Windows, Linux and Android. Free, no ads, no account.

- **Plays your files:** FLAC, MP3, WAV, OGG, Opus, M4A/AAC, Apple Lossless, WMA, AIFF and more. Playlists, queue, shuffle, repeat one or all, a ten-band equalizer.
- **Your music on your phone, anywhere:** the Android app plays from your computer, goes on with the screen off, and can keep songs for when there's no connection.
- **CDs:** copy a CD to FLAC, WAV or MP3 with names and cover filled in, and burn music CDs that play in any CD player.
- **Music videos:** save YouTube links with their pictures, sort them into playlists and watch them in YouTube's own player inside Europa. The videos stay on YouTube.
- **Podcasts and audiobooks:** add a podcast by its name or address. Both remember where you stopped, with speed control and skip buttons.
- **Radio:** stations from all over the world by name or kind of music, or by their address.
- **Friends:** profiles with pictures and banners, shared playlists, and listening or watching together. No company in between.
- **Small player:** on Windows, a little Europa stays on top of other windows while something plays.
- **Looks:** the real Europa turns in the middle, with the controls wrapped round it. Change its colors and the sky, or use classic Winamp skins (`.wsz`).
- **Last.fm:** what you play on any device can be added to your profile. Off until you connect it.

## Start

**Windows 10 or 11:** open `Europa.exe` and choose your music folder. Windows may warn about an unknown publisher, because Europa isn't signed with a paid certificate: choose *More info*, then *Run anyway*.

**Linux:** `chmod +x europa && ./europa`. It uses Brave, Chrome, Chromium or Edge for its window. Extras, only if you want them: `ffmpeg` (WMA, Apple Lossless and burning other kinds than FLAC, WAV and AIFF), `wodim` (burning), `lame` (copying to MP3). To use a CD drive your account must be in the group `cdrom`.

**Android 8 or newer:** install `Europa.apk`.

## Listen on your phone

1. In Europa on the computer, open **Phone** and turn sharing on. If Windows asks about the network, choose *Allow*.
2. Press **Make a code**, and type the address and the code into the app. A code works once, for ten minutes.

At home that's all. From anywhere else, install [Tailscale](https://tailscale.com) on the computer and the phone with the same account, and use the address marked "anywhere".

The computer has to be on and awake. **The connection isn't encrypted by Europa itself.** Tailscale encrypts it; don't open Europa's port to the internet directly.

## Music videos

Open **Videos** and paste a YouTube link. When [Brave](https://brave.com) is installed, Europa draws its window with it, and Brave's own shield then works on the videos too; another browser can be chosen in Settings. Some owners only allow their video on YouTube itself; Europa then offers to open it there. On Android, videos open in the YouTube app or the browser.

A YouTube playlist can be brought in with **Import a playlist** (public or unlisted ones, up to 200 videos), and be brought up to date later from its menu.

The loop button under a video loops it, or its whole playlist. Starting music closes the video.

## The widget

On Android, Europa has a widget: the moon with what's playing, and buttons that work without opening the app. Add it from *More > Put Europa on the home screen*, or from your home screen's list of widgets. It can be made larger and smaller.

## Podcasts and audiobooks

Open **Podcasts** and type a name, or paste a podcast's address (its RSS feed, its own page, or its page at Apple Podcasts). Audiobooks are part of the Library, under **Books**: `.m4b` files, folders named "Audiobooks", and anything you mark as an audiobook in Settings or on an album's page.

## Friends

Each person runs their own Europa, and the two talk straight to each other. Everything friends exchange is sealed with a key only those two have.

1. Under **Friends**, press **Invite a friend** and send them the link. It works once, within a week.
2. They press **I got a link** and paste it.

The two computers need a way to each other. In one home that's there already. Otherwise use [Tailscale](https://tailscale.com): share your computer with your friend from its admin page. It's enough if one of you can reach the other, but to let friends hear *your* music, sharing has to be on in your Europa.

Press the two rings next to a friend to listen or watch **together**. Everyone can press play, pause and next. Videos come from YouTube for each of you; songs come from the one who plays them, only while they're on. Rooms work in the window on a computer; phones show friends and profiles.

**Share** on a playlist's page sends it to one friend, or puts it on your profile for all of them.

## Updates

Europa looks for a new version on GitHub, checks that it's signed by Solless, and puts it in place when you close Europa. Without a window it waits until nobody has listened for a while. The Android app gets its updates through your computer, and Android asks before it installs one. *Update by itself* in Settings switches this off.

## Running Europa as a server

On a Linux computer without a screen:

```sh
./europa --server --music /srv/music     # shares on port 47960; --port changes that
./europa --pair                          # prints a code for a phone or another computer
```

To start it with the computer, put this in `~/.config/systemd/user/europa.service` (with your own places), then run `systemctl --user enable --now europa` and `sudo loginctl enable-linger $USER`:

```ini
[Unit]
Description=Europa music server
[Service]
ExecStart=%h/europa --server --music /srv/music
Restart=on-failure
[Install]
WantedBy=default.target
```

On Windows, turn on *Start with Windows* in Settings. Other computers can open the same address in a browser.

## Last.fm

In Settings, get a free key from Last.fm (any name, callback address empty), copy the two codes to Europa and press **Connect**.

## What goes over the internet

Nothing, except: a CD's track lengths to [MusicBrainz](https://musicbrainz.org) to find its names (and the cover from the Cover Art Archive), what you play to Last.fm if you connect it, what YouTube's player needs when you add or watch a video, a podcast's name to Apple's podcast list and a station's to [Radio Browser](https://www.radio-browser.info) when you search for one, a look at GitHub for new versions, and to your friends what your profile shows.

## Building from source

Go 1.27 or newer. In PowerShell set `$env:GOOS` and so on instead of writing them in front.

```sh
python tools/winres.py europa.ico 0.5.0
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o dist/Europa.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/europa .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/europa-arm64 .
go test .
```

Android: see the top of `android/build.sh`. The version is in `main.go`, `android/AndroidManifest.xml` and the `winres.py` line. `--pretend-cd folder` uses a folder of songs as if it were a CD drive.

Save (commit) the code before building a release, so that the programs carry a clean mark of what they were made from. For a release: `go run ./tools/signrelease -key update.key -version 0.5.0 -out dist Europa.exe europa-linux europa-arm64 Europa.apk`, and add the two files it writes. A fork puts its own project and public key in `update.go`.

MIT license. By Solless. Pictures and fonts: [web/CREDITS.txt](web/CREDITS.txt), [web/fonts/LICENSES.txt](web/fonts/LICENSES.txt).

# hitoiki

[日本語](README.ja.md)

Pixel-art rain, snow and starry nights for your terminal. Run one command and the whole screen turns into a night scene.

![A command typed in the left pane fills the right pane with rain over a city, snow on a temple, then a starry sky over a railway station](docs/demo.gif)

- On rainy nights, city lights reflect off the wet street. On snowy nights, snow slowly piles up on the roofs and the ground. Ease it off all the way and the sky clears to the moon and the Milky Way
- Six scenes: a city, rice paddies below the mountains, the sea, a factory district, a temple, and a railway station. The factory flare burns only under a starry sky, and a Shinkansen crosses the viaduct behind the station now and then. The station's commuter trains wear the colors of real lines around Tokyo or Osaka, picked at random
- Press `enter` for a bolt of lightning, or a shooting star when the sky is clear
- Press `q` to quit and get your screen back as it was
- In terminals that support [OSC 7577](https://www.superlogical.com/rex/docs/build/program-resume), the current scene and weather are restored automatically when the terminal restarts

"Hitoiki" (一息) is Japanese for "a breather".

## Install and run

With [Homebrew](https://brew.sh/) on macOS or Linux:

```sh
brew install sho-hata/tap/hitoiki
```

With Go 1.27 or later:

```sh
go install github.com/sho-hata/hitoiki@latest
```

The binary goes to `$(go env GOPATH)/bin`, so make sure that is on your PATH.

Prebuilt binaries for macOS, Linux and Windows are on the [releases page](https://github.com/sho-hata/hitoiki/releases). They are built on GitHub Actions and carry a signed record of the source and workflow they came from, which you can check with the [GitHub CLI](https://cli.github.com/):

```sh
gh attestation verify hitoiki_v1.0.0_darwin_arm64.zip --repo sho-hata/hitoiki \
  --signer-workflow sho-hata/hitoiki/.github/workflows/release-build.yaml
```

```sh
hitoiki                 # rain
hitoiki -snow           # snow
hitoiki -stars          # starry sky
hitoiki -thunder        # thunderstorm
hitoiki -snow -thunder  # thundersnow
hitoiki -bg sea -stars  # starry sky over the sea
```

### Updating

When a newer version is out, a faint `update available` notice appears just above the key hints, unless the terminal is too narrow for it. To install it:

```sh
hitoiki -update
```

If you installed it with Homebrew, this runs `brew upgrade`. Otherwise it downloads the release, checks it against `SHA256SUMS`, and replaces the binary.

hitoiki asks GitHub for the latest version each time it starts. To turn that off, set the environment variable `HITOIKI_NO_UPDATE_CHECK` to any value, such as `1`.

## Keys

Once it is running, you can change both the weather and the scene from the keyboard.

![Using only the keyboard, the scene goes from rain and lightning over a city to snow, a blizzard on the paddies, a storm at sea, then a starry sky over the sea, a factory, a temple and a railway station](docs/keys.gif)

| Key | Action |
|---|---|
| `b` | Next scene: city → paddy → sea → factory → temple → station |
| `s` | Switch between rain and snow (rain melts the snow on the ground) |
| `t` | Turn lightning on / off |
| `enter` | Strike a bolt of lightning. Under a starry sky, send a shooting star |
| `↑` `↓` (`k` `j`) | Harder / lighter, from 0 to 5. At 0 the sky clears to stars; go back up and the previous weather returns. Rain at 5 is a storm, with some lightning even when it is turned off |
| `←` `→` (`h` `l`) | Push the wind left / right |
| `space` | Pause |
| `q` `esc` `Ctrl-C` | Quit |

The current weather and the available keys are always shown faintly on the bottom line. At around 80 columns the hints are shortened, and narrower terminals show only the weather. Under a starry sky, `s`, `t` and the wind keys do nothing and disappear from the hints. Snow on the ground stays.

## Options

| Option | Default | Description |
|---|---|---|
| `-bg PLACE` | `city` | Scene: `city` / `paddy` (mountains and rice paddies) / `sea` / `factory` / `temple` / `station` |
| `-snow` | off | Snow instead of rain |
| `-thunder` | off | Add lightning. Works with `-snow` |
| `-level 0..5` | 3 | How hard it falls. 0 is a starry sky. With `-thunder`, higher levels also bring more lightning |
| `-stars` | off | Starry sky. Same as `-level 0`, and takes precedence over `-level`. With `-snow`, you get a starry sky over snow-covered ground |
| `-wind -3..3` | 1 | Wind. Negative blows left, positive blows right |
| `-fps 1..60` | 24 | Frames per second |
| `-seed N` | random | Number that decides the scenery. The same number at the same screen size gives the same scenery |
| `-color MODE` | `auto` | `truecolor` / `256` / `auto` (decided from `COLORTERM`) |
| `-lang MODE` | `auto` | Language of the screen, help and errors: `en` / `ja` / `auto` (Japanese if `LC_ALL`, `LC_MESSAGES` or `LANG` says so, otherwise English) |
| `-update` | off | Install the latest release, if there is a newer one, and exit |

It is designed for terminals of 80×24 or larger. 256 colors cannot express navy blue, so the night sky turns gray. If drawing is slow, for example over SSH, lower `-fps`.

**Flashing lights:** the screen brightens slightly when lightning strikes. The flash is kept soft, but you can trigger it repeatedly with `enter`, so take care if you are sensitive to flashing lights.

## How it works

Each character is an upper half block (`▀`) with separate foreground and background colors, which gives two pixels per cell. There are no images, only text.

## License

[MIT](LICENSE)

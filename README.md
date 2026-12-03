<div align="center">

<img src="winres/icon.png" width="120" alt="HL Graffiti">

# HL Graffiti

**Спреи (граффити) для Half-Life и Counter-Strike 1.6**<br>
**Sprays (graffiti) for Half-Life and Counter-Strike 1.6**

[![Release](https://img.shields.io/github/v/release/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter?color=orange)](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/total?color=orange)](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/releases)
[![CI](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/actions/workflows/ci.yml/badge.svg)](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**[Русский](#русский) · [English](#english)**

</div>

## Русский

**Создание спреев для Half-Life, Counter-Strike 1.6 и других игр на движке GoldSrc.** Превратите любую картинку в спрей (граффити) и установите его в игру одним нажатием. Бесплатно, с открытым исходным кодом и без установщика: одна программа, которая просто запускается.

![HL Graffiti](docs/screenshot-ru.png)

### Возможности

- **Два вида спреев.** *Цветной*: до 255 цветов и прозрачный фон. *Одноцветный*: классический спрей одного цвета с плавными краями, цвет — любой.
- **Качественное преобразование.** Цвета подбираются в перцептивном пространстве Oklab (median cut с уточнением k-means), дизеринг Флойда — Стейнберга, Аткинсона или Байера. Мип-уровни считаются в линейном свете, поэтому спрей хорошо выглядит и издалека.
- **Кадрирование.** Вписать, заполнить или растянуть, масштаб, сдвиг, поворот, отражение, обрезка пустых краёв, плавное масштабирование или пиксель-арт.
- **Удаление фона.** Автоматически или по цвету, с допуском; яркость, контраст, насыщенность и гамма.
- **Живой предпросмотр** ровно того, что нарисует игра: на шахматке, на стене, на тёмном или светлом фоне, с приглушённым освещением и пиксельным увеличением.
- **Проверка как в движке.** Каждый спрей проверяется по тем же правилам, что и в движке GoldSrc (`hw.dll` текущей Steam-версии), поэтому игра его не отвергнет.
- **Безопасные размеры.** Классические спреи (до 14 336 пикселей, например 128×112) работают во всех версиях игры; большие, до 256×256, — в текущей Steam-версии.
- **Сама находит игры.** Библиотеки Steam, не-Steam сборки и папки, которые вы добавите. Поддерживаются все моды GoldSrc: Counter-Strike, Condition Zero, Half-Life, Day of Defeat, Team Fortress Classic, Sven Co-op, Opposing Force, Ricochet, Deathmatch Classic и другие.
- **Ваш спрей не пропадёт.** Игра перезаписывает `tempdecal.wad`, когда вы нажимаете «ОК» в настройках мультиплеера; HL Graffiti может сделать файл «только для чтения» и сохраняет копию прежнего спрея.
- **Проверяет `config.cfg`.** Показывает, включены ли отправка и загрузка спреев и какой клавишей наносится спрей, и включает их одним нажатием.
- **Просмотр спреев.** Открывает `tempdecal.wad`, любой WAD3-файл и `custom.hpk`, где игра хранит спреи других игроков. Любой можно сохранить в PNG или сделать своим.
- **Много форматов.** PNG, JPG, GIF (любой кадр), BMP, WEBP, TGA, TIFF, WAD и HPK. Перетаскивание, вставка через Ctrl+V или открытие файла.
- **Русский и английский** языки, переключаются в любой момент.
- **Консольная утилита** для скриптов и серверов.

### Скачать и запустить

Скачайте архив для своей системы со страницы [последнего релиза](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/releases/latest) и распакуйте в любую папку.

| Система | Архив |
| --- | --- |
| Windows 10 и 11, 64-бит | `HLGraffiti-…-windows-amd64.zip` |
| Windows 10 и 11, 32-бит | `HLGraffiti-…-windows-386.zip` |
| Windows на ARM | `HLGraffiti-…-windows-arm64.zip` |
| Linux | `HLGraffiti-…-linux-amd64.tar.gz` или `linux-arm64.tar.gz` |
| macOS | `HLGraffiti-…-darwin-arm64.zip` (Apple Silicon) или `darwin-amd64.zip` (Intel) |

- **Windows**: запустите `HLGraffiti.exe`. Окно использует Microsoft Edge WebView2 — он входит в Windows; если его нет, интерфейс откроется в браузере. Программа не подписана платным сертификатом, поэтому Windows может показать «Система Windows защитила ваш компьютер»: нажмите «Подробнее» → «Выполнить в любом случае».
- **Linux и macOS**: запустите `hlgraffiti`, интерфейс откроется в браузере. Если macOS не даёт запустить программу, разрешите её в «Системные настройки → Конфиденциальность и безопасность».

Контрольные суммы SHA-256 всех архивов лежат в файле `SHA256SUMS.txt` каждого релиза. Настройки хранятся в `%AppData%\HLGraffiti` (в Linux — `~/.config/HLGraffiti`, в macOS — `~/Library/Application Support/HLGraffiti`). Ничего не устанавливается.

### Как пользоваться

1. Перетащите картинку в окно, нажмите **Выбрать картинку** или вставьте её через Ctrl+V.
2. Выберите **Цветной** или **Одноцветный**, настройте размер, кадрирование, фон и цвета.
3. Отметьте игры справа и нажмите **Установить**.
4. В игре нажмите **T** (`impulse 201`), чтобы нанести спрей. Если игра была запущена, переподключитесь к серверу: игра читает спрей при подключении.

Другие игроки увидят ваш спрей, если у вас `cl_allowupload 1`, сервер разрешает загрузку (`sv_allowupload 1`), а у них `cl_allowdownload 1`. Вкладка **Игры** показывает эти настройки. Ответы на другие вопросы — на вкладке **Справка** в программе.

### Командная строка

```
hlgraffiti-cli install logo.png                      # в cstrike (или valve) всех найденных игр
hlgraffiti-cli install logo.png --mod cstrike,valve --mode gradient --tint "#00a7ff"
hlgraffiti-cli convert logo.png -o tempdecal.wad --size 128x112
hlgraffiti-cli info tempdecal.wad                    # примет ли игра этот спрей?
hlgraffiti-cli extract custom.hpk -o sprays          # спреи других игроков в PNG
hlgraffiti-cli games                                 # игры, моды и их спреи
hlgraffiti-cli lock | unlock | restore [папка мода]
```

Все параметры: `hlgraffiti-cli help`. Сообщения выводятся на русском или английском (`--lang ru|en`).

### Как устроены спреи

Спрей — это файл `tempdecal.wad` в папке мода (`cstrike`, `valve`, `czero`…): WAD3-архив с одним 8-битным изображением, его мип-уровнями и палитрой на 256 цветов. Движок рисует его одним из двух способов:

- если последний цвет палитры — чистый синий `#0000FF`, спрей **цветной**, а этот цвет прозрачный;
- иначе спрей **одноцветный**: он рисуется последним цветом палитры, а значение каждого пикселя — его непрозрачность.

Когда вы заходите на сервер, игра отправляет спрей другим игрокам, и они хранят его в своём `custom.hpk`.

### Сборка из исходников

Нужен [Go](https://go.dev/dl/) 1.26 или новее. Компилятор C и другие инструменты не нужны.

```
go build -ldflags "-H windowsgui" -o HLGraffiti.exe ./cmd/hlgraffiti
go build -o hlgraffiti-cli.exe ./cmd/hlgraffiti-cli
go test ./...
```

`build.ps1` (Windows) и `build.sh` (Linux, macOS) собирают архивы для релиза в папку `dist/`. Иконка, манифест и сведения о версии для Windows лежат в файлах `rsrc_windows_*.syso`; `go run ./tools/genicon` рисует иконку, а `go run ./tools/genres -version 1.2.3` записывает эти файлы заново. Чтобы выпустить новую версию, достаточно отправить тег вида `v1.2.3`: GitHub Actions проверит код, соберёт архивы для всех систем и опубликует релиз.

| Папка | Что внутри |
| --- | --- |
| `cmd/hlgraffiti` | программа: локальный веб-сервер и её окно |
| `cmd/hlgraffiti-cli` | консольная утилита |
| `internal/wad`, `internal/hpak` | файлы спреев: чтение, запись, проверки движка |
| `internal/spray` | преобразование картинки в спрей |
| `internal/imageio` | форматы изображений, TGA, анимированный GIF |
| `internal/games` | поиск игр, установка, `config.cfg` |
| `internal/app` | интерфейс (`web/`) и его API |
| `internal/i18n` | переводы: по одному JSON-файлу на язык |
| `internal/ui` | окно (WebView2), диалоги |

Чтобы добавить язык, достаточно добавить один файл в `internal/i18n/locales`; тест проверит, что в нём есть все строки.

### Поддержать проект

HL Graffiti делается в свободное время. Если программа вернула вам частичку старых добрых времён, проект можно поддержать:

- [Ko-fi](https://ko-fi.com/AristarhUcolov)
- [Buy Me a Coffee](https://buymeacoffee.com/Aristarh.Ucolov)
- [DonationAlerts](https://donationalerts.com/c/aristarh_ucolov)

Сообщения об ошибках, идеи и pull request'ы тоже очень приветствуются.

### Лицензия

[MIT](LICENSE). HL Graffiti не связан с Valve Corporation и не одобрен ею. Half-Life и Counter-Strike — товарные знаки Valve Corporation.

[↑ Наверх](#hl-graffiti)

## English

**Spray maker for Half-Life, Counter-Strike 1.6 and other GoldSrc games.** Turn any picture into a spray (graffiti) and put it into the game in one click. Free, open source, no installer: one program that just runs.

![HL Graffiti](docs/screenshot-en.png)

### Features

- **Two kinds of sprays.** *Color*: up to 255 colors and a transparent background. *Monochrome*: the classic one-color spray with smooth edges, in any color you like.
- **Good conversion.** Colors are picked in the perceptual Oklab space (median cut refined with k-means), with Floyd–Steinberg, Atkinson or Bayer dithering. Mipmaps are made in linear light, so the spray looks right from far away too.
- **Framing tools.** Fit, fill or stretch, zoom, shift, rotate, mirror, trim empty edges, smooth or pixel-art scaling.
- **Background removal.** Automatic or by color, with tolerance; brightness, contrast, saturation and gamma.
- **Live preview** that shows exactly what the game draws, on a checkerboard, a wall, dark or light, with dimmed lighting and pixel zoom.
- **Checked like the engine checks.** Every spray is validated with the same rules as the GoldSrc engine (`hw.dll` of the current Steam version), so the game will not reject it.
- **Safe size limits.** Classic sprays (up to 14,336 pixels, e.g. 128×112) work in every version of the game; large sprays up to 256×256 work in the current Steam version.
- **Finds your games.** Steam libraries, non-Steam installations and folders you add. Every GoldSrc mod is supported: Counter-Strike, Condition Zero, Half-Life, Day of Defeat, Team Fortress Classic, Sven Co-op, Opposing Force, Ricochet, Deathmatch Classic and others.
- **Your spray stays.** The game rewrites `tempdecal.wad` when you press OK in its Multiplayer options; HL Graffiti can make the file read-only and keeps a copy of the previous spray.
- **Checks `config.cfg`.** Shows whether spray upload and download are on and which key sprays, and turns them on in one click.
- **Spray viewer.** Opens `tempdecal.wad`, any WAD3 file and `custom.hpk`, where the game keeps the sprays of other players. Save any of them as PNG or make it yours.
- **Many formats.** PNG, JPG, GIF (every frame), BMP, WEBP, TGA, TIFF, WAD and HPK. Drag and drop, paste with Ctrl+V or open a file.
- **English and Russian**, switchable at any time.
- **Command line tool** for scripts and servers.

### Download and run

Get the archive for your system from the [latest release](https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter/releases/latest) and unpack it anywhere.

| System | Archive |
| --- | --- |
| Windows 10 and 11, 64-bit | `HLGraffiti-…-windows-amd64.zip` |
| Windows 10 and 11, 32-bit | `HLGraffiti-…-windows-386.zip` |
| Windows on ARM | `HLGraffiti-…-windows-arm64.zip` |
| Linux | `HLGraffiti-…-linux-amd64.tar.gz` or `linux-arm64.tar.gz` |
| macOS | `HLGraffiti-…-darwin-arm64.zip` (Apple Silicon) or `darwin-amd64.zip` (Intel) |

- **Windows**: run `HLGraffiti.exe`. The window uses Microsoft Edge WebView2, which is part of Windows; without it the interface opens in your web browser. The program is not signed with a paid certificate, so Windows may say "Windows protected your PC": click "More info", then "Run anyway".
- **Linux and macOS**: run `hlgraffiti`; the interface opens in your web browser. If macOS refuses to start it, allow it in System Settings → Privacy & Security.

The SHA-256 checksums of all archives are in the `SHA256SUMS.txt` file of every release. The settings are kept in `%AppData%\HLGraffiti` (`~/.config/HLGraffiti` on Linux, `~/Library/Application Support/HLGraffiti` on macOS). Nothing is installed.

### How to use it

1. Drop a picture onto the window, click **Choose image** or paste it with Ctrl+V.
2. Choose **Color** or **Monochrome**, then adjust the size, framing, background and colors.
3. Tick the games on the right and press **Install**.
4. In the game press **T** (`impulse 201`) to spray. If the game was running, reconnect to the server: the game reads the spray when it connects.

Others see your spray when you have `cl_allowupload 1`, the server allows uploads (`sv_allowupload 1`) and they have `cl_allowdownload 1`. The **Games** tab shows these settings. More answers are on the **Help** tab of the program.

### Command line

```
hlgraffiti-cli install logo.png                      # into cstrike (or valve) of every game found
hlgraffiti-cli install logo.png --mod cstrike,valve --mode gradient --tint "#00a7ff"
hlgraffiti-cli convert logo.png -o tempdecal.wad --size 128x112
hlgraffiti-cli info tempdecal.wad                    # will the game accept it?
hlgraffiti-cli extract custom.hpk -o sprays          # other players' sprays as PNG
hlgraffiti-cli games                                 # games, mods and their sprays
hlgraffiti-cli lock | unlock | restore [mod folder]
```

Run `hlgraffiti-cli help` for every option. Messages are in English or Russian (`--lang en|ru`).

### How sprays work

A spray is the file `tempdecal.wad` in the mod folder (`cstrike`, `valve`, `czero`…): a WAD3 archive with one 8-bit image, its mipmaps and a 256-color palette. The engine draws it in one of two ways:

- if the last palette color is pure blue `#0000FF`, the spray is in **color** and that color is transparent;
- otherwise the spray is **monochrome**: it is painted with the last palette color and every pixel value is its opacity.

When you join a server, the game sends the spray to the other players, who keep it in their `custom.hpk`.

### Building from source

You need [Go](https://go.dev/dl/) 1.26 or newer. No C compiler and no other tools are needed.

```
go build -ldflags "-H windowsgui" -o HLGraffiti.exe ./cmd/hlgraffiti
go build -o hlgraffiti-cli.exe ./cmd/hlgraffiti-cli
go test ./...
```

`build.ps1` (Windows) and `build.sh` (Linux, macOS) make the release archives in `dist/`. The Windows icon, manifest and version information are in the `rsrc_windows_*.syso` files; `go run ./tools/genicon` draws the icon and `go run ./tools/genres -version 1.2.3` writes them again. To publish a new version, push a tag such as `v1.2.3`: GitHub Actions tests the code, builds the archives for every system and publishes the release.

| Folder | Contents |
| --- | --- |
| `cmd/hlgraffiti` | the app: a local web server and its window |
| `cmd/hlgraffiti-cli` | the command line tool |
| `internal/wad`, `internal/hpak` | spray files: reading, writing, the engine's checks |
| `internal/spray` | picture to spray conversion |
| `internal/imageio` | picture formats, TGA, animated GIF |
| `internal/games` | finding games, installing, `config.cfg` |
| `internal/app` | the interface (`web/`) and its API |
| `internal/i18n` | translations: one JSON file per language |
| `internal/ui` | the window (WebView2), dialogs |

Adding a language means adding one file to `internal/i18n/locales`; a test checks that it has every string.

### Support the project

HL Graffiti is made in free time. If it brought back a bit of the good old days, you can support it:

- [Ko-fi](https://ko-fi.com/AristarhUcolov)
- [Buy Me a Coffee](https://buymeacoffee.com/Aristarh.Ucolov)
- [DonationAlerts](https://donationalerts.com/c/aristarh_ucolov)

Bug reports, ideas and pull requests are welcome too.

### License

[MIT](LICENSE). HL Graffiti is not affiliated with or endorsed by Valve Corporation. Half-Life and Counter-Strike are trademarks of Valve Corporation.

[↑ Back to top](#hl-graffiti)

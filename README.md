# Chromium & Google Chrome Policy Generator

A small, single-file program for Windows, macOS and Linux that helps administrators build managed-policy files for **Chromium** and **Google Chrome** with tickboxes instead of hand-written JSON. Pick the browser in the toolbar, and the program shows the policies that browser supports.

Every time it starts, it downloads the official policy templates ([policy_templates.zip](https://dl.google.com/dl/edgedl/chrome/policy/policy_templates.zip)) and reads the policy list inside, so new policies show up without updating the program. The zip is over 100 MB, but the program fetches only the part it needs (under 10 MB). A copy of the policy list is built in, so it also works offline.

The output is Linux managed-policy JSON for **Chromium** or **Google Chrome**, ready for **UniconOS / Unicon eLux** (`/setup/chromium/managed/` or `/setup/google-chrome/managed/`) or for a standard Linux install (`/etc/chromium/policies/…` or `/etc/opt/chrome/policies/…`).

## Download

Go to the [latest release](https://github.com/mathiastornblom/chromium-policy-generator/releases/latest) and download the file for your system:

| System | File |
| --- | --- |
| Windows (most PCs) | `chromium-policy-generator-<version>-windows-amd64.exe` |
| Windows on ARM | `chromium-policy-generator-<version>-windows-arm64.exe` |
| macOS, Apple silicon (M1 and later) | `chromium-policy-generator-<version>-darwin-arm64` |
| macOS, Intel | `chromium-policy-generator-<version>-darwin-amd64` |
| Linux, x86-64 | `chromium-policy-generator-<version>-linux-amd64` |
| Linux, ARM64 | `chromium-policy-generator-<version>-linux-arm64` |

`SHA256SUMS.txt` in each release lists the checksums.

There is nothing to install. The program is one file.

## Start it

**Windows:** double-click the `.exe`. If SmartScreen warns about an unknown publisher, choose *More info* → *Run anyway* (the binaries are not code-signed).

**macOS:** in Terminal:

```bash
chmod +x chromium-policy-generator-*-darwin-*
xattr -d com.apple.quarantine chromium-policy-generator-*-darwin-*
./chromium-policy-generator-*-darwin-*
```

The `xattr` line is needed once, because the binary is not signed by Apple.

**Linux:**

```bash
chmod +x chromium-policy-generator-*-linux-*
./chromium-policy-generator-*-linux-*
```

The program starts a small web server on your own computer (`http://127.0.0.1:8766`) and opens it in your browser. Nothing is sent anywhere; the only downloads are the policy templates and the community templates list. To quit, press **Ctrl+C** in the terminal window (or close that window); closing the browser tab leaves the program running.

### Policy templates download

When the program starts, it downloads the policy templates in the background, and a bar at the top of the page shows the progress. If the download fails, for example because a firewall or proxy blocks `dl.google.com`, the DNS lookup fails or the connection times out, a warning says why, which built-in version is used instead, and how to fix it, with a **Retry** button. The same reason is printed in the terminal window.

Behind a proxy, set `HTTPS_PROXY` before starting the program, for example `HTTPS_PROXY=http://proxy.example:8080 ./chromium-policy-generator-…`. On Windows, use `set HTTPS_PROXY=…` in a command prompt first.

Click **Refresh** at the top right to download the templates again at any time.

## Build a policy file

The screen works like a policy editor in a management console: two steps on the left, **Select Settings** and **Summary**.

### 1. Select Settings

- **Browser:** pick **Chromium** (default) or **Google Chrome** in the toolbar. With Google Chrome you see every policy you can set. With Chromium you see only the policies that apply to Chromium (see *Settings only for Google Chrome* below). The browser also decides the default output folder and file name. Your choice is saved with your selection.
- **Target version:** use the platform and version drop-downs in the toolbar to choose the *platform* (Linux by default, or Windows, macOS, ChromeOS, all platforms) and the browser *version* your devices run, or *Latest*. Only settings supported in that version, according to each policy's "Supported on" data, are listed and exported.
- **Find settings:** pick a category under *View by category*, or type in *Search* (press `/` to jump there, `Esc` to clear). Search covers policy names, captions, descriptions and categories. Click *Setting* in the table header to sort A–Z or Z–A.
- **Read about a setting:** click `›` on a row to expand its description, its type and options, the versions it is supported on, and a link to the online policy documentation. Deprecated policies are marked *deprecated*.
- **Select settings:**
  - tick the box on a row to include it with its default value (the example from the templates, when there is one);
  - on on/off settings, click **Enable** or **Disable** for a one-click choice;
  - click **Edit** (or double-click the name) to open **Edit Setting**. It has *Enabled / Disabled* for on/off settings and a typed form for the others: a text box for strings, a number box for integers, a drop-down for settings with fixed options (integer or string), one value per line (or tickboxes) for lists, and a JSON box for dictionaries. *Use default value* leaves the setting out. **Save** keeps your changes and **Cancel** throws them away.
- **Mandatory or recommended:** the *Level* column shows whether each setting can be mandatory, recommended or both. In **Edit Setting**, choose *Mandatory* (users can't change it) or *Recommended* (a default users can change). Only settings that the templates mark as "Can Be Recommended" can be recommended. This matters for standard Linux installs, which have a separate recommended folder. On UniconOS every file goes to `/setup/chromium/managed/`, so every setting is applied as mandatory there.
- **Conflicting settings:** some settings have no effect while another setting is selected, for example *DefaultDownloadDirectory* when *DownloadDirectory* is set, *AutoplayAllowlist* when *AutoplayAllowed* is Enabled, or a deprecated policy when its replacement is set. Such a row is greyed out with a padlock and can't be ticked. Hover over it to see which setting blocks it and the sentence from the policy description that says so. A setting you had already selected stays selected but greyed, so you can untick it or change the other setting.
- **Settings only for Google Chrome:** some policies only work in Google Chrome: Gemini and other generative AI features, Google Lens, Chrome Enterprise cloud management, Chrome Remote Desktop (`RemoteAccessHost…`) and Google account sign-in and sync. With **Chromium** picked they are hidden from the table, the categories and search. If you had already selected some (or imported a file with them), they stay in your selection but are left out of the Chromium file, and the summary lists them as not included. Pick **Google Chrome** to bring them back. Google's templates don't say which policies are Chrome-only, so this list is curated by hand (see `chromeonly.go`) and applied every time the templates are read.
- **Review:** the toolbar shows how many settings are selected, and each category shows its count. Tick **View selected only** to see just your selection.
- **Next** goes to the summary. **Clear all** removes the whole selection.

### 2. Summary

Lists every selected setting with its value and level, with **Edit** and **Remove** on each row. On the right:

- **Target:** *UniconOS / eLux* (default) or *Other Linux*. The folder depends on the browser you picked; the summary shows where to copy each file.
- **Files:** *One file with all settings* (default), or *Separate files for mandatory and recommended settings*.
- Check the live preview, set the file name, and click **Download** (or **Copy**). With separate files, the footer **Download** button downloads both.

A warning appears when settings marked *Recommended* would be applied as mandatory, for example on UniconOS, when a selected setting has no effect because another selected setting overrides it, and a note lists selected settings that were left out because they only work in Google Chrome.

The default file names are `chromium-policies.json` and `chromium-recommended.json`, or `chrome-policies.json` and `chrome-recommended.json` with Google Chrome. A name starting with `chromium` or `chrome` follows the browser picker; other names are kept.

### Start from a template

Click **Templates** at the top right to start from a ready-made set of settings, such as *Kiosk: one web app*, *Shared PC: nothing left behind*, *Privacy: send less data*, *Security baseline* or *Thin client baseline*. **Add to selection** merges a template into your selection; **Replace selection** starts from the template alone. **Show settings** lists what a template sets, and marks values that would replace ones you already chose.

Templates come from the community repository [mathiastornblom/browser-policy-templates](https://github.com/mathiastornblom/browser-policy-templates) (the `chromium/` folder, shared with the Edge and Firefox generators). The program downloads the newest list when it starts and keeps a built-in copy for when it is offline or GitHub is blocked; the panel says which one you see, and **Refresh** downloads again.

Every value is checked against the policy templates when you load a template. Settings that don't exist in the chosen browser, platform or version, or that have the wrong type of value, are skipped and listed. Templates that only work in Google Chrome can be used when Google Chrome is the browser. Some templates hold example values, such as an intranet address: those settings are marked **check value** in the table and the summary until you edit them.

**Template sources** (at the bottom of the panel) lists where the templates come from: the community repository, the template repositories it lists in its `sources.json`, and any repository you add yourself. Type `owner/name` or paste a GitHub link and click **Add source** to read your team's own template repository; it must be public and have the same layout (`chromium/index.json`). Templates from other sources say where they come from. Sources you add are saved in the browser, like your selection.

To make your own, select the settings and open **Save your selection as a template** at the bottom of the Templates panel. It downloads a template file that you can load again with **Import…**, or share by adding it to the community repository with a pull request (see its CONTRIBUTING page).

### Help and guided tour

The **?** button at the top right (or the `?` key) opens a help panel with a quick start and short explanations of every part of the program, and a button to take the guided tour. The tour starts by itself the first time you open the program, and points out the toolbar, categories, search, a setting row, Templates, Import and the summary.

### Import an earlier file

Click **Import…** at the top right, or drag a `.json` file onto the page. Both a plain policy file and one wrapped in `{"policies": …}` are accepted, and so are template files. The settings in the file are added to the current selection (use **Clear all** first to start over). A file whose name contains `recommended` is imported as recommended settings, any other file as mandatory. Settings that don't exist in the templates, or whose value has the wrong type, are reported and skipped.

Your current selection, browser, version and file names are also saved in the browser and come back the next time you start the program. They are saved per address, so if the program had to pick another port because 8766 was busy, start it again when the port is free, or import your file.

### Output format

A plain JSON object of policy names and values, which is what Chromium and Google Chrome on Linux read:

```json
{
  "HomepageLocation": "https://intranet.example.com",
  "RestoreOnStartup": 4
}
```

## Deploy to UniconOS (Unicon eLux)

| Browser | Folder on the device |
| --- | --- |
| Chromium | `/setup/chromium/managed/` |
| Google Chrome | `/setup/google-chrome/managed/` |

The Google Chrome folder is the one eLux's own Chrome scripts use. The steps below use the Chromium folder; for Google Chrome, use `/setup/google-chrome/managed/` instead.

On UniconOS, every Chromium policy file goes to **`/setup/chromium/managed/`**. You can upload one file with all settings, or several files (for example one per topic); they all go in the same folder, and Chromium combines them. Settings in this folder are applied as mandatory, so users can't change them.

1. In the Scout Console, open **Advanced device configuration → Files** (*Files configured for transfer*) for the devices.
2. Add each downloaded `.json` file as a source, with a destination in `/setup/chromium/managed/`, for example `/setup/chromium/managed/policies.json`.
3. Restart the devices. Open `chrome://policy` in the browser to check the active policies.

When two files in the folder set the same policy, the browser uses the file whose name sorts last, and it doesn't merge lists across files. Avoid setting one policy in two of your own files.

### Settings eLux sets itself

eLux puts its own files in `/setup/google-chrome/managed/` too: `unicon_default_settings.json`, `unicon_extension_blocklist.json` (all extensions blocked), `unicon_url_blocklist.json` (`file://` blocked except the Downloads folder), `unicon_startup_settings.json` (proxy, single sign-on servers, download folder, local file access, home page and Home button of each application in Scout), `unicon_prompt_suppression.json` (no password and autofill prompts, when SuppressPrompts is on) and `google_chrome_memory_saver.json` (with the memory saver feature).

eLux's Chromium package uses `/setup/chromium/managed/` and has fewer files: `unicon_default_settings.json` (all extensions blocked, the Kerberos library) and `unicon_startup_settings.json` (proxy, download folder and the proxy's single sign-on server for each application in Scout). Its launcher also turns off background networking and every extension that isn't loaded with `--load-extension`, unless Chromium is started with `--enable-remote-extensions`. It still writes two policies that current Chromium no longer reads: `URLBlacklist` (so `file://` is **not** blocked; set `URLBlocklist` yourself if you want that) and `ExtensionManifestV2Availability`.

The app shows the list for the browser you picked.

With UniconOS as the target, the app marks these settings with an **eLux** tag (expand the row to see what eLux sets and when), and the summary tells you which value wins with your file name:

- With the default name (`chrome-policies.json`), your file sorts before eLux's files, so **eLux's values win**. Set those values in Scout instead. This keeps eLux's own protections in place.
- If you do mean to replace an eLux value, give your file a name that sorts after eLux's, for example `zz-chrome-policies.json`. The summary then lists which eLux values your file replaces.
- The summary marks each such setting **eLux wins** or **overrides eLux**, and its message has buttons to rename the file either way (**Use my values** / **Let eLux's values win**) or to remove the settings from your file. With separate files for the two levels, only the file that holds the setting is renamed.
- With the Chrome Enterprise (CEP) feature, eLux removes its extension and `file://` blocks so the cloud console manages them. `ExtensionInstallBlocklist`, `URLBlocklist` or `URLAllowlist` in your file would override the console there.

The list is in [`web/elux.json`](web/elux.json), one entry per file and browser; a test checks that every policy name in it exists, and that the old names eLux still writes really are gone.

## Other Linux systems

Choose *Other Linux* as the target in the summary, and *Separate files* if you use recommended settings. The usual folders are:

| Browser | Mandatory | Recommended |
| --- | --- | --- |
| Chromium (Debian, Ubuntu `.deb`, Fedora, Arch and most other distribution packages) | `/etc/chromium/policies/managed/` | `/etc/chromium/policies/recommended/` |
| Google Chrome (Google's `.deb` and `.rpm`) | `/etc/opt/chrome/policies/managed/` | `/etc/opt/chrome/policies/recommended/` |

Paths vary by distribution and packaging. Snap and Flatpak builds in particular read policies from other places (the Ubuntu Chromium snap, for example, uses `/etc/chromium-browser/policies/managed/`), and a distribution may patch the path. Check your package's documentation, and open `chrome://policy` to confirm the browser loaded your file.

## New versions

When the program starts, it asks GitHub (`api.github.com`) once whether a newer release is out. If there is one, a banner at the top names the new version and links to its download page. **What's new** opens the release notes of every release since the one you run, so you can see which features and fixes you would get. **✕** hides the banner until an even newer version comes out. The check is skipped with `-offline` or `-no-update-check`, and if GitHub can't be reached the program says nothing and works as usual.

## Command-line options

```
-addr string     address to listen on (default "127.0.0.1:8766"; port 0 picks a free port)
-no-browser      do not open a web browser automatically
-offline         use the built-in copies of the policy templates and community templates instead of downloading them
-templates-url   where to download policy_templates.zip from (default: Google's official URL), for example a local mirror
-community-url   where to download the community templates from (default: the chromium/index.json of browser-policy-templates), for example a fork
-sources-url     where to download the list of other template repositories from (default: sources.json of browser-policy-templates)
-no-update-check do not ask GitHub whether a newer version of this program is out
-releases-url    where to ask for the list of releases (default: this repository's GitHub releases API)
-version         print the version and exit
```

If port 8766 is taken, the program picks a free port and prints the address.

## Build from source

Needs [Go](https://go.dev/dl/) 1.24 or newer.

```bash
go build -o chromium-policy-generator .
```

Cross-compile for another system, for example Windows:

```bash
GOOS=windows GOARCH=amd64 go build -o chromium-policy-generator.exe .
```

To refresh the built-in offline copy of the policy list:

```bash
curl -fsSL -o /tmp/policy_templates.zip https://dl.google.com/dl/edgedl/chrome/policy/policy_templates.zip
unzip -p /tmp/policy_templates.zip common/html/en-US/chrome_policy_list.html | gzip -9n > templates/chrome_policy_list.html.gz
unzip -p /tmp/policy_templates.zip VERSION > templates/VERSION
```

To refresh the built-in copy of the community templates:

```bash
curl -fsSL -o community/chromium.json https://raw.githubusercontent.com/mathiastornblom/browser-policy-templates/main/chromium/index.json
go test ./...   # checks every template against the built-in policy list
```

### Where the policy data comes from

The templates zip no longer contains `policy_templates.json`; it has Windows ADMX/ADM files and an HTML policy list per language. The program parses `common/html/en-US/chrome_policy_list.html`, which has every policy's data type, options, "Supported on" versions, supported features (such as *Can Be Recommended*), description and example values.

The conflict rules are read from the policy descriptions each time the list is parsed, so a newly downloaded list brings its own rules. The program looks for sentences such as "This policy has no effect if X is set", "If X is set to Disabled, this policy is ignored", "X overrides this policy" and "This policy is deprecated, please use X instead". Rules that only apply to some URLs or some values of a list are left out, so a lock always means the whole setting is ignored.

## Releases

Releases are built by GitHub Actions (`.github/workflows/release.yml`). Pushing a tag that starts with `v` builds binaries for Windows, macOS and Linux (amd64 and arm64), bundles the newest policy list and community templates as the offline copies, and publishes them with checksums on the Releases page:

```bash
git tag v1.0.0
git push origin v1.0.0
```

## License

MIT, see [LICENSE](LICENSE). The bundled policy list in `templates/` comes from the Chromium project's policy templates and keeps its own license (BSD-style). This project is not affiliated with or endorsed by Google or Unicon.

package catalog

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/caracal-dev/caracal-software-installer/internal/downloadindex"
)

type Action struct {
	Title string
	Exec  []string
}

type Link struct {
	Label string
	URL   string
}

type License struct {
	Label string
	URL   string
	Kind  string
}

type Package struct {
	ID                string
	Name              string
	Vendor            string
	Summary           string
	Description       string
	Notes             []string
	Links             []Link
	ExternalActionURL string
	SoftwareTypes     []string
	OpenSource        bool
	HasFreeVersion    bool
	License           *License
	AvailabilityNote  string
	InstalledMarkers  []string
	InstallActions    []Action
	UninstallActions  []Action
}

type Subcategory struct {
	ID          string
	Name        string
	Description string
	Packages    []*Package
}

type Category struct {
	ID            string
	Name          string
	Description   string
	Accent        string
	Subcategories []*Subcategory
}

func Build(scriptDir string, downloadLookup map[string]downloadindex.Entry) []*Category {
	script := func(name string, args ...string) []string {
		exec := []string{"bash", filepath.Join(scriptDir, name)}
		return append(exec, args...)
	}
	sudoScript := func(name string) []string {
		return []string{"sudo", "bash", filepath.Join(scriptDir, name)}
	}
	mustEntry := func(id string) downloadindex.Entry {
		entry, ok := downloadLookup[id]
		if !ok {
			panic(fmt.Sprintf("download index entry not found for package id %s", id))
		}
		return entry
	}
	trimTrailingEmpty := func(values []string) []string {
		last := len(values) - 1
		for last >= 0 && values[last] == "" {
			last--
		}
		return values[:last+1]
	}
	archiveInstall := func(id string) []string {
		entry := mustEntry(id)
		args := trimTrailingEmpty([]string{
			id,
			entry["name"],
			entry["url"],
			entry["primary_bundle_name"],
			entry["formats"],
			entry["data_dir_name"],
			entry["data_target_name"],
		})
		return append([]string{"bash", filepath.Join(scriptDir, "install-plugin-archive.sh")}, args...)
	}
	archiveUninstall := func(id string) []string {
		entry := mustEntry(id)
		args := trimTrailingEmpty([]string{
			id,
			entry["primary_bundle_name"],
			entry["formats"],
			entry["data_target_name"],
		})
		return append([]string{"bash", filepath.Join(scriptDir, "uninstall-plugin-archive.sh")}, args...)
	}
	sourceInstall := func(id string) []string {
		return script("install-source-plugin.sh", id, mustEntry(id)["name"])
	}
	sourceUninstall := func(projectName string, displayName string) []string {
		return script("uninstall-source-plugin.sh", projectName, displayName)
	}
	splitFormats := func(raw string) []string {
		if raw == "" {
			return nil
		}

		parts := strings.Split(raw, ",")
		formats := make([]string, 0, len(parts))
		for _, part := range parts {
			format := strings.TrimSpace(part)
			if format == "" {
				continue
			}
			formats = append(formats, format)
		}
		return formats
	}
	formatLabel := func(format string) string {
		switch format {
		case "clap":
			return "CLAP"
		case "vst":
			return "VST2"
		case "vst3":
			return "VST3"
		case "lv2":
			return "LV2"
		default:
			return strings.ToUpper(format)
		}
	}
	addSoftwareType := func(seen map[string]struct{}, ordered *[]string, kind string) {
		if kind == "" {
			return
		}
		if _, ok := seen[kind]; ok {
			return
		}
		seen[kind] = struct{}{}
		*ordered = append(*ordered, kind)
	}
	joinLabels := func(values []string) string {
		switch len(values) {
		case 0:
			return ""
		case 1:
			return values[0]
		case 2:
			return values[0] + " and " + values[1]
		default:
			return strings.Join(values[:len(values)-1], ", ") + ", and " + values[len(values)-1]
		}
	}
	archiveTargets := func(id string) string {
		entry := mustEntry(id)
		formats := splitFormats(entry["formats"])
		if len(formats) == 0 {
			return "plugin payloads"
		}

		labels := make([]string, 0, len(formats))
		for _, format := range formats {
			labels = append(labels, formatLabel(format))
		}

		suffix := " plugin targets"
		if len(labels) == 1 {
			suffix = " plugin target"
		}

		return joinLabels(labels) + suffix
	}
	archiveInstalledMarkers := func(id string) []string {
		entry := mustEntry(id)
		primaryBundleName := entry["primary_bundle_name"]
		formats := splitFormats(entry["formats"])
		markers := make([]string, 0, len(formats)+2)
		markers = append(markers, ".local/share/caracal-software-installer/manifests/"+id+".txt")

		if primaryBundleName != "" {
			for _, format := range formats {
				switch format {
				case "clap":
					markers = append(markers, ".clap/"+primaryBundleName+".clap")
				case "vst":
					markers = append(markers, ".vst/"+primaryBundleName+".so")
				case "vst3":
					markers = append(markers, ".vst3/"+primaryBundleName+".vst3")
				case "lv2":
					markers = append(markers, ".lv2/"+primaryBundleName+".lv2")
				}
			}
		}

		dataTargetName := entry["data_target_name"]
		if dataTargetName == "" {
			dataTargetName = entry["data_dir_name"]
		}
		if dataTargetName != "" {
			markers = append(markers, "Audio Assault/PluginData/Audio Assault/"+dataTargetName)
		}

		return markers
	}
	linkForID := func(id string) []Link {
		return linksForEntry(mustEntry(id))
	}
	downloadWithinApp := func(id string) bool {
		value := strings.TrimSpace(mustEntry(id)["dl_within_app"])
		if value == "" {
			return true
		}
		return !strings.EqualFold(value, "false")
	}
	externalActionURLForID := func(id string) string {
		entry := mustEntry(id)
		if entry["url"] != "" {
			return entry["url"]
		}
		return entry["project_website"]
	}
	boolFieldForID := func(id string, field string, defaultValue bool) bool {
		return boolField(mustEntry(id), field, defaultValue)
	}
	softwareTypesForPackage := func(pkg *Package) []string {
		entry := mustEntry(pkg.ID)
		seen := make(map[string]struct{}, 4)
		ordered := make([]string, 0, 4)

		for _, format := range splitFormats(entry["formats"]) {
			switch format {
			case "clap":
				addSoftwareType(seen, &ordered, "clap")
			case "vst", "vst3":
				addSoftwareType(seen, &ordered, "vst")
			case "lv2":
				addSoftwareType(seen, &ordered, "lv2")
			}
		}

		for _, marker := range pkg.InstalledMarkers {
			switch {
			case strings.Contains(marker, ".clap") || strings.Contains(marker, "/clap/"):
				addSoftwareType(seen, &ordered, "clap")
			case strings.Contains(marker, ".vst3") || strings.Contains(marker, ".vst/") || strings.Contains(marker, "/vst/"):
				addSoftwareType(seen, &ordered, "vst")
			case strings.Contains(marker, ".lv2") || strings.Contains(marker, "/lv2/"):
				addSoftwareType(seen, &ordered, "lv2")
			}
			if strings.Contains(marker, "/bin/") || strings.Contains(marker, ".desktop") {
				addSoftwareType(seen, &ordered, "standalone")
			}
		}

		switch pkg.ID {
		case "cardinal", "surge-xt":
			addSoftwareType(seen, &ordered, "clap")
			addSoftwareType(seen, &ordered, "lv2")
		case "yoshimi":
			addSoftwareType(seen, &ordered, "lv2")
		}

		if len(ordered) == 0 && strings.TrimSpace(entry["formats"]) == "" {
			addSoftwareType(seen, &ordered, "standalone")
		}

		preferredOrder := []string{"standalone", "clap", "vst", "lv2"}
		reordered := make([]string, 0, len(ordered))
		for _, kind := range preferredOrder {
			if _, ok := seen[kind]; ok {
				reordered = append(reordered, kind)
			}
		}
		return reordered
	}
	genericArchivePackage := func(id string, vendor string, summary string) *Package {
		entry := mustEntry(id)
		name := entry["name"]
		installedMarkers := archiveInstalledMarkers(id)
		if !downloadWithinApp(id) {
			return &Package{
				ID:          id,
				Name:        name,
				Vendor:      vendor,
				Summary:     summary,
				Description: "Opens the upstream project page so you can download the current Linux build directly from the developer.",
				Notes: []string{
					"Download is handled on the developer website rather than inside the installer.",
				},
				Links:             linkForID(id),
				ExternalActionURL: externalActionURLForID(id),
				AvailabilityNote:  "Use Get From Site to open the upstream download page in your browser.",
				InstalledMarkers:  installedMarkers,
				UninstallActions: []Action{
					{Title: fmt.Sprintf("Uninstall %s", name), Exec: archiveUninstall(id)},
				},
			}
		}
		return &Package{
			ID:          id,
			Name:        name,
			Vendor:      vendor,
			Summary:     summary,
			Description: fmt.Sprintf("Downloads the upstream Linux payload and installs the contained %s into the current user's plugin directories.", archiveTargets(id)),
			Notes: []string{
				"Does not require sudo.",
				"Installed as a user-local plugin so it works cleanly on immutable systems.",
			},
			Links:            linkForID(id),
			InstalledMarkers: installedMarkers,
			InstallActions: []Action{
				{Title: fmt.Sprintf("Install %s", name), Exec: archiveInstall(id)},
			},
			UninstallActions: []Action{
				{Title: fmt.Sprintf("Uninstall %s", name), Exec: archiveUninstall(id)},
			},
		}
	}
	alienDebPackage := func(id string, vendor string, summary string) *Package {
		entry := mustEntry(id)
		name := entry["name"]
		return &Package{
			ID:          id,
			Name:        name,
			Vendor:      vendor,
			Summary:     summary,
			Description: fmt.Sprintf("Downloads the upstream Debian package, extracts it, and installs the contained %s into the current user's plugin directories.", archiveTargets(id)),
			Notes: []string{
				"Does not require sudo.",
				"Installed as a user-local plugin so it works cleanly on immutable systems.",
			},
			Links:            linkForID(id),
			InstalledMarkers: archiveInstalledMarkers(id),
			InstallActions: []Action{
				{Title: fmt.Sprintf("Install %s", name), Exec: archiveInstall(id)},
			},
			UninstallActions: []Action{
				{Title: fmt.Sprintf("Uninstall %s", name), Exec: archiveUninstall(id)},
			},
		}
	}
	appImagePackage := func(id string, vendor string, summary string, searchToken string) *Package {
		entry := mustEntry(id)
		name := entry["name"]
		return &Package{
			ID:          id,
			Name:        name,
			Vendor:      vendor,
			Summary:     summary,
			Description: "Downloads the upstream AppImage, then uses AppImageLauncher's ail-cli to integrate it into the desktop session without GUI interaction. If AppImageLauncher is unavailable or fails, installs the AppImage manually with a user desktop entry.",
			Notes: []string{
				"Does not require sudo.",
				"Uses ail-cli for desktop integration when available.",
				"Falls back to a manual install in ~/Applications.",
			},
			Links: linkForID(id),
			InstalledMarkers: []string{
				"Applications/" + id + ".appimage",
				"Applications/*" + searchToken + "*.appimage",
				"AppImages/" + id + ".appimage",
				"AppImages/*" + searchToken + "*.appimage",
				".local/share/applications/*" + searchToken + "*.desktop",
			},
			InstallActions: []Action{
				{Title: fmt.Sprintf("Install %s", name), Exec: script("install-appimage-with-ail-cli.sh", id, name, entry["url"])},
			},
			UninstallActions: []Action{
				{Title: fmt.Sprintf("Uninstall %s", name), Exec: script("uninstall-appimage-with-ail-cli.sh", id, searchToken)},
			},
		}
	}
	portableZipInstall := func(id string, executableName string, wrapperName string, desktopID string, comment string) []string {
		entry := mustEntry(id)
		return script("install-portable-zip-app.sh", id, entry["name"], entry["version"], entry["url"], executableName, wrapperName, desktopID, comment)
	}
	portableZipUninstall := func(id string, wrapperName string, desktopID string) []string {
		return script("uninstall-portable-zip-app.sh", id, wrapperName, desktopID)
	}
	categories := []*Category{
		{
			ID:          "daws",
			Name:        "DAWs",
			Description: "Workstation and sequencer installs that complement the default Caracal toolset.",
			Accent:      "#7dd3fc",
			Subcategories: []*Subcategory{
				{
					ID:          "commercial-daws",
					Name:        "Commercial DAWs",
					Description: "Optional commercial workstation installs that currently live in Caracal's post-install flow.",
					Packages: []*Package{
						{
							ID:          "mixbus",
							Name:        "Mixbus",
							Vendor:      "Solid State Logic",
							Summary:     "Full-featured DAW with analog-style mixing workflow.",
							Description: "Downloads the upstream Mixbus tarball, extracts the bundled .run installer, and executes it as a system installer.",
							Notes: []string{
								"Requires sudo because the upstream installer writes system paths.",
								"The upstream .run installer may still present its own prompts.",
							},
							Links: linkForID("mixbus"),
							InstalledMarkers: []string{
								"/opt/Mixbus*",
								"/usr/local/share/applications/*mixbus*.desktop",
								"/usr/share/applications/*mixbus*.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Mixbus", Exec: sudoScript("install-mixbus.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Mixbus", Exec: sudoScript("uninstall-mixbus.sh")},
							},
						},
						{
							ID:          "reaper",
							Name:        "REAPER",
							Vendor:      "Cockos",
							Summary:     "Fast commercial DAW with unrestricted evaluation.",
							Description: "Installs REAPER into /opt/REAPER (or /var/opt/REAPER on immutable systems where /opt is read-only) and publishes desktop entries and icons in /usr/local (or /var/usrlocal plus the target user's ~/.local/share). The installer also seeds plugin search paths in the target user's REAPER config when sudo is used.",
							Notes: []string{
								"Requires sudo because it writes to the system install and integration prefixes.",
								"Preserves compatibility with Caracal's existing REAPER install approach.",
							},
							Links: linkForID("reaper"),
							InstalledMarkers: []string{
								"/opt/REAPER/reaper",
								"/var/opt/REAPER/reaper",
								"/usr/local/share/applications/cockos-reaper.desktop",
								"/var/usrlocal/share/applications/cockos-reaper.desktop",
							},
							InstallActions: []Action{
								{Title: "Install REAPER", Exec: sudoScript("install-reaper.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall REAPER", Exec: sudoScript("uninstall-reaper.sh")},
							},
						},
						{
							ID:          "renoise",
							Name:        "Renoise",
							Vendor:      "Renoise",
							Summary:     "Tracker-style DAW with demo-mode installer.",
							Description: "Installs the current Renoise demo into /opt/renoise, adds a wrapper command, desktop integration, MIME metadata, and icons in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"The shipped installer targets the demo build until license activation happens inside Renoise.",
							},
							Links: linkForID("renoise"),
							InstalledMarkers: []string{
								"/opt/renoise/renoise",
								"/usr/local/share/applications/renoise.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Renoise", Exec: sudoScript("install-renoise.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Renoise", Exec: sudoScript("uninstall-renoise.sh")},
							},
						},
						{
							ID:          "bitwig-studio",
							Name:        "Bitwig Studio",
							Vendor:      "Bitwig",
							Summary:     "Commercial DAW with native Linux support.",
							Description: "Downloads the official Bitwig .deb, extracts it into /opt/bitwig-studio, and publishes desktop integration through /usr/local so it survives immutable image updates.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"Bitwig itself still requires a valid upstream license.",
							},
							Links: linkForID("bitwig-studio"),
							InstalledMarkers: []string{
								"/opt/bitwig-studio/bitwig-studio",
								"/usr/local/share/applications/bitwig-studio.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Bitwig Studio", Exec: sudoScript("install-bitwig.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Bitwig Studio", Exec: sudoScript("uninstall-bitwig.sh")},
							},
						},
						{
							ID:          "tape-16",
							Name:        "Tape 16",
							Vendor:      "EMR Music Group",
							Summary:     "A decisive 16-track tape workflow for modern sessions.",
							Description: "Opens the upstream project page so you can download the current Linux build directly from the developer. Once downloaded, the installer extracts the appropriate display-server .deb (Wayland or X11) and installs the app into /opt/tape-16 with desktop integration in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"The installer auto-detects Wayland vs X11 and picks the matching .deb profile.",
								"Download the Linux ZIP from the developer site first, then right-click to install with Caracal.",
							},
							Links: linkForID("tape-16"),
							InstalledMarkers: []string{
								"/opt/tape-16/tape16",
								"/usr/local/bin/tape16",
								"/usr/local/share/applications/tape16.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Tape 16", Exec: sudoScript("install-tape-16.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Tape 16", Exec: sudoScript("uninstall-tape-16.sh")},
							},
						},
					},
				},
				{
					ID:          "open-and-free-daws",
					Name:        "Open & Free DAWs",
					Description: "Sequencers and workstation-style tools available as free or open-source Linux builds.",
					Packages: []*Package{
						appImagePackage("audacity", "Audacity", "Open-source cross-platform audio editor and recorder distributed as a Linux AppImage.", "audacity"),
						appImagePackage("helio", "Helio", "Open-source music sequencer for desktop and mobile platforms.", "helio"),
						appImagePackage("shoopdaloop", "Sander Vocke", "Live looping application with DAW elements distributed as an AppImage.", "shoopdaloop"),
						appImagePackage("stargate", "Stargate", "Cross-platform all-in-one DAW and plugin suite distributed as an AppImage.", "stargate"),
						appImagePackage("lmms", "LMMS", "Cross-platform open-source digital audio workstation distributed as a Linux AppImage.", "lmms"),
						{
							ID:          "zrythm",
							Name:        "Zrythm",
							Vendor:      "Zrythm",
							Summary:     "Highly automated and intuitive digital audio workstation.",
							Description: "Downloads the upstream Zrythm trial installer ZIP and installs its payload into /opt with desktop integration in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"Runs a non-interactive Caracal wrapper instead of the upstream install.sh prompt flow.",
							},
							Links: linkForID("zrythm"),
							InstalledMarkers: []string{
								"/opt/zrythm",
								"/opt/zrythm-trial-1.0.0/bin/zrythm_launch",
								"/usr/local/share/applications/org.zrythm.Zrythm-installer.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Zrythm", Exec: sudoScript("install-zrythm.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Zrythm", Exec: sudoScript("uninstall-zrythm.sh")},
							},
						},
					},
				},
			},
		},
		{
			ID:          "virtual-instruments",
			Name:        "Virtual Instruments",
			Description: "Synths, modular environments, drums, and sample players available as optional installs.",
			Accent:      "#f59e0b",
			Subcategories: []*Subcategory{
				{
					ID:          "open-synths",
					Name:        "Open Synths",
					Description: "Native instruments that fit well into the Caracal plugin path layout.",
					Packages: []*Package{
						{
							ID:          "sunvox",
							Name:        "SunVox",
							Vendor:      "Warmplace",
							Summary:     "Modular tracker and synth studio distributed as a portable ZIP archive.",
							Description: "Downloads the official SunVox Linux ZIP, installs it under /opt/caracal/warmplace/sunvox, and creates a wrapper plus desktop entry in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"SunVox uses a portable archive layout rather than a distro-native package.",
							},
							Links: linkForID("sunvox"),
							InstalledMarkers: []string{
								"/usr/local/bin/sunvox",
								"/usr/local/share/applications/sunvox.desktop",
							},
							InstallActions: []Action{
								{Title: "Install SunVox", Exec: sudoScript("install-sunvox.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall SunVox", Exec: sudoScript("uninstall-sunvox.sh")},
							},
						},
						{
							ID:          "virtual-ans",
							Name:        "Virtual ANS",
							Vendor:      "Warmplace",
							Summary:     "Spectral drawing synthesizer distributed as a portable ZIP archive.",
							Description: "Downloads the official Virtual ANS Linux ZIP, installs it under /opt/caracal/warmplace/virtual-ans, and creates a wrapper plus desktop entry in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"Distributed upstream as a portable archive with the Linux launcher inside the extracted folder.",
							},
							Links: linkForID("virtual-ans"),
							InstalledMarkers: []string{
								"/usr/local/bin/virtual-ans",
								"/usr/local/share/applications/virtual-ans.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Virtual ANS", Exec: sudoScript("install-virtual-ans.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Virtual ANS", Exec: sudoScript("uninstall-virtual-ans.sh")},
							},
						},
						{
							ID:          "cardinal",
							Name:        "Cardinal",
							Vendor:      "DISTRHO",
							Summary:     "VCV Rack-derived modular environment with standalone and plugin targets.",
							Description: "Downloads the official Cardinal Linux bundle and installs the standalone binaries plus VST, VST3, LV2, and CLAP targets into /usr/local for immutable-system compatibility.",
							Notes: []string{
								"Requires sudo because it writes to /usr/local/bin and /usr/local/lib64.",
								"This replaces the previous image-baked Cardinal install path.",
							},
							Links: linkForID("cardinal"),
							InstalledMarkers: []string{
								"/usr/local/bin/Cardinal",
								"/usr/local/lib64/vst3/Cardinal.vst3",
							},
							InstallActions: []Action{
								{Title: "Install Cardinal", Exec: sudoScript("install-cardinal.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Cardinal", Exec: sudoScript("uninstall-cardinal.sh")},
							},
						},
						{
							ID:          "vcv-rack-2",
							Name:        "VCV Rack 2",
							Vendor:      "VCV",
							Summary:     "Open-source virtual Eurorack environment distributed as a portable ZIP archive.",
							Description: "Downloads the upstream VCV Rack Free ZIP into the current user's local Caracal app directory, then creates a user-local wrapper and desktop entry.",
							Notes: []string{
								"Does not require sudo.",
								"Runs from a user-local portable app directory so it works cleanly on immutable systems.",
							},
							Links: linkForID("vcv-rack-2"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/apps/vcv-rack-2/current/Rack",
								".local/bin/vcv-rack-2",
								".local/share/applications/vcv-rack-2.desktop",
							},
							InstallActions: []Action{
								{Title: "Install VCV Rack 2", Exec: portableZipInstall("vcv-rack-2", "Rack", "vcv-rack-2", "vcv-rack-2", "Open-source virtual Eurorack DAW")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall VCV Rack 2", Exec: portableZipUninstall("vcv-rack-2", "vcv-rack-2", "vcv-rack-2")},
							},
						},
						{
							ID:          "mod-desktop",
							Name:        "MOD Desktop",
							Vendor:      "MOD Audio",
							Summary:     "MOD's modular pedalboard environment reimagined as a standalone desktop application.",
							Description: "Downloads the official MOD Desktop tarball, extracts the bundled app folder into /opt/mod-desktop (writable on atomic Fedora via /var/opt), and publishes a system wrapper plus desktop entry in /usr/local.",
							Notes: []string{
								"Requires sudo because it writes to /opt and /usr/local.",
								"Ships its own Python runtime, jackd, and libjack, so the install does not pull in extra OS packages on the immutable image.",
								"Builds custom pedalboards, chains plugins, and sculpts tones without needing a MOD hardware device.",
							},
							Links: linkForID("mod-desktop"),
							InstalledMarkers: []string{
								"/opt/mod-desktop/mod-desktop/mod-desktop",
								"/usr/local/bin/mod-desktop",
								"/usr/local/share/applications/mod-desktop.desktop",
							},
							InstallActions: []Action{
								{Title: "Install MOD Desktop", Exec: sudoScript("install-mod-desktop.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall MOD Desktop", Exec: sudoScript("uninstall-mod-desktop.sh")},
							},
						},
						{
							ID:          "surge-xt",
							Name:        "Surge XT",
							Vendor:      "Surge Synth Team",
							Summary:     "Open-source hybrid synthesizer installed from the upstream RPM payload.",
							Description: "Downloads the upstream Surge XT RPM, extracts its payload without layering the OS image, and mirrors the relevant binaries, plugins, and desktop files into /usr/local.",
							Notes: []string{
								"Requires sudo because it writes into /usr/local.",
								"Uses archive extraction rather than dnf layering so it works as a post-install action on Caracal.",
							},
							Links: linkForID("surge-xt"),
							InstalledMarkers: []string{
								"/usr/local/bin/*surge*",
								"/usr/local/lib64/vst3/*Surge*",
							},
							InstallActions: []Action{
								{Title: "Install Surge XT", Exec: sudoScript("install-surge-xt.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Surge XT", Exec: sudoScript("uninstall-surge-xt.sh")},
							},
						},
						genericArchivePackage("wavetable", "FigBug", "Two-oscillator wavetable synth with VST, VST3, and LV2 targets."),
						genericArchivePackage("ob-xf", "Surge Synth Team", "Open-source OB-style synth distributed as Linux plugin bundles."),
						genericArchivePackage("odin2", "TheWaveWarden", "Hybrid synth distributed as a Linux archive with CLAP and VST3 targets."),
						genericArchivePackage("actuate", "ardura", "FM/PM additive synth with macro-controlled performance layers, distributed as a Linux CLAP and VST3 archive."),
						genericArchivePackage("audible-planets", "gregrecco67", "Granular additive synth focused on evolving textures and atmospheric pads, distributed as a Linux LV2 bundle."),
						alienDebPackage("chow-kick", "Chowdhury DSP", "808-style drum synth with built-in sequencer, distributed as a Linux Debian package."),
						genericArchivePackage("fluida", "brummer10", "Additive FM synth focused on rich harmonic textures, distributed as a Linux LV2 bundle."),
						genericArchivePackage("geonkick-basic", "quamplex", "Percussive synth/sampler with built-in step sequencer, distributed as a Linux LV2 and VST3 archive."),
						genericArchivePackage("jc303", "midilab", "Roland TB-303-style acid bass synthesizer, distributed as a Linux CLAP, VST3, and LV2 archive."),
						genericArchivePackage("js80p", "attilammagyar", "Vector phase-distortion synth inspired by the Yamaha SY77/SY99 series, distributed as a Linux VST3 archive."),
						{
							ID:          "tal-noisemaker",
							Name:        "TAL-Noisemaker",
							Vendor:      "TAL Software",
							Summary:     "Free virtual analog synth installed from TAL's Linux archive.",
							Description: "Downloads TAL-Noisemaker and installs the contained CLAP, VST3, VST2, and LV2 payloads into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"Installed as a user-local plugin set so it works cleanly on immutable systems.",
							},
							Links: linkForID("tal-noisemaker"),
							InstalledMarkers: []string{
								".clap/TAL-NoiseMaker.clap",
								".vst3/TAL-NoiseMaker.vst3",
								".vst/libTAL-NoiseMaker.so",
								".lv2/TAL-NoiseMaker.lv2",
							},
							InstallActions: []Action{
								{Title: "Install TAL-Noisemaker", Exec: archiveInstall("tal-noisemaker")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall TAL-Noisemaker", Exec: archiveUninstall("tal-noisemaker")},
							},
						},
						genericArchivePackage("dexed", "DISTRHO Ports", "DX7-inspired synth distributed as a Linux LV2 bundle."),
						genericArchivePackage("juce-opl", "DISTRHO Ports", "FM synth inspired by classic sound cards and packaged as a Linux LV2 bundle."),
						genericArchivePackage("obxd", "DISTRHO Ports", "OB-inspired synth distributed as a Linux LV2 bundle."),
						genericArchivePackage("vex", "DISTRHO Ports", "Three-oscillator subtractive synth distributed as a Linux LV2 bundle."),
						genericArchivePackage("wolpertinger", "DISTRHO Ports", "Polyphonic subtractive synth distributed as a Linux LV2 bundle."),
						genericArchivePackage("ripplerx", "tiagolr", "Physical modeling synth distributed as Linux VST3 and LV2 bundles."),
						{
							ID:          "yoshimi",
							Name:        "Yoshimi",
							Vendor:      "Yoshimi",
							Summary:     "Open-source synth built from source into ~/.local.",
							Description: "Downloads the current Yoshimi source archive, builds it locally, and installs its standalone and plugin payloads into the current user's ~/.local tree.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so make and the required development libraries must already be available.",
							},
							Links: linkForID("yoshimi"),
							InstalledMarkers: []string{
								".local/bin/yoshimi",
							},
							InstallActions: []Action{
								{Title: "Install Yoshimi", Exec: sourceInstall("yoshimi")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Yoshimi", Exec: sourceUninstall("yoshimi", "Yoshimi")},
							},
						},
						{
							ID:          "synthv1",
							Name:        "Synthv1",
							Vendor:      "rncbc",
							Summary:     "Subtractive synth built from source into ~/.local.",
							Description: "Downloads the current Synthv1 source archive, builds it locally, and installs its binary and plugin bundles into the current user's ~/.local tree.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so make and the required development libraries must already be available.",
							},
							Links: linkForID("synthv1"),
							InstalledMarkers: []string{
								".local/lib/lv2/synthv1.lv2",
								".local/bin/synthv1",
							},
							InstallActions: []Action{
								{Title: "Install Synthv1", Exec: sourceInstall("synthv1")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Synthv1", Exec: sourceUninstall("synthv1", "Synthv1")},
							},
						},
						{
							ID:          "padhv1",
							Name:        "Padhv1",
							Vendor:      "rncbc",
							Summary:     "Pad-oriented synth built from source into ~/.local.",
							Description: "Downloads the current Padhv1 source archive, builds it locally, and installs its binary and plugin bundles into the current user's ~/.local tree.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so make and the required development libraries must already be available.",
							},
							Links: linkForID("padhv1"),
							InstalledMarkers: []string{
								".local/lib/lv2/padhv1.lv2",
								".local/bin/padhv1",
							},
							InstallActions: []Action{
								{Title: "Install Padhv1", Exec: sourceInstall("padhv1")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Padhv1", Exec: sourceUninstall("padhv1", "Padhv1")},
							},
						},
						genericArchivePackage("ensoniq", "sojusrecords", "Ensoniq SD-1 inspired synth packaged as a Linux VST3 archive."),
						genericArchivePackage("kr106", "kayrockscreenprinting", "Vintage-inspired synth distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("tb4006", "Robot Planet", "Bassline synth distributed as a Linux VST3 archive."),
						genericArchivePackage("suboctb", "yimrakhee", "Sub-octave focused synth packaged with CLAP and VST3 targets."),
						genericArchivePackage("floe-vst", "floe audio", "Synth voice distributed as a Linux VST3 archive."),
						genericArchivePackage("floe-clap", "floe audio", "Synth voice distributed as a Linux CLAP archive."),
						genericArchivePackage("termenflux", "Hergezod", "Open-source Theremin-style instrument distributed as a Linux LV2 archive."),
						genericArchivePackage("commodore-64-sid", "Socalabs", "Commodore 64 SID chip emulation distributed as a Linux Debian package."),
						genericArchivePackage("nes-rp2a03", "Socalabs", "Nintendo Entertainment System RP2A03 chip emulation distributed as a Linux Debian package."),
						genericArchivePackage("nintendo-gameboy-papu", "Socalabs", "Nintendo Gameboy PAPU chip emulation distributed as a Linux Debian package."),
						genericArchivePackage("socalabs-organ", "Socalabs", "Classic tonewheel organ emulation distributed as a Linux Debian package."),
						genericArchivePackage("resonarium-instrument", "Gabriel Soule", "MPE-compatible physical modeling synth based on coupled string waveguide models, distributed as a Linux VST3 archive."),
						genericArchivePackage("six-sines", "baconpaul", "Six-operator audio-rate inter-modulation synth with PM/AM depth, distributed as a Linux CLAP and VST3 archive."),
						genericArchivePackage("terrain", "Aaron Anderson", "Wave-terrain synthesis instrument with per-sample trajectory and terrain calculation, distributed as a Linux CLAP and VST3 archive."),
						{
							ID:          "verdalis-suite",
							Name:        "Verdalis Suite",
							Vendor:      "Ravetracer",
							Summary:     "Suite of ten synthesised weather and nature instruments — nothing sampled — shipped as CLAP and VST3 pairs.",
							Description: "Downloads the upstream release ZIP and installs the ten Linux CLAP and VST3 instrument bundles into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"Installs only the linux payload so the Windows bundles that share the same names cannot clobber the Linux plugins.",
								"Installs as user-local plugins so it works cleanly on immutable systems.",
								"Factory presets ship inside each VST3 bundle.",
							},
							Links: linkForID("verdalis-suite"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/manifests/verdalis-suite.txt",
								".vst3/ChirpParade.vst3",
								".clap/ChirpParade.clap",
							},
							InstallActions: []Action{
								{Title: "Install Verdalis Suite", Exec: script("install-verdalis-suite.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Verdalis Suite", Exec: script("uninstall-verdalis-suite.sh")},
							},
						},
						genericArchivePackage("opensynth1", "Lets Dig", "Tribute-focused synthesizer plugin with its own DSP shaping, UI, preset handling, and ADSR behaviour, distributed as a Linux VST3 archive."),
						genericArchivePackage("piano", "SocaLabs", "Synthesizer distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("sega-master-system-sn76489", "SocaLabs", "Synthesizer distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("sfx8", "SocaLabs", "Synthesizer distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("voc-vocal-synth", "SocaLabs", "Synthesizer distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("andes", "Artem Popov", "Synthesizer distributed as Linux vst bundles."),
						genericArchivePackage("grainbow", "Brady Boettcher", "Synthesizer distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("octasine", "Joakim Frostegård", "Synthesizer distributed as Linux clap, vst bundles."),
						genericArchivePackage("amsynth", "Nick Dowell", "Synthesizer distributed as Linux lv2, vst bundles."),
						genericArchivePackage("niner", "Hyperfocus DSP", "Synthesizer distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("jove", "DatanoiseTV", "Synthesizer distributed as Linux vst3 bundles."),
						genericArchivePackage("uhhyou-plugins", "ryukau", "Synthesizer distributed as Linux vst3 bundles."),
						genericArchivePackage("galdr", "Sognevo", "Synthesizer distributed as Linux vst3, clap bundles."),
						genericArchivePackage("overtonium", "Dehli Musikk", "Synthesizer distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("simple303", "Fadedlimes", "Synthesizer distributed as Linux vst3 bundles."),
						genericArchivePackage("mechanodd", "FX-Mechanics", "Synthesizer distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("image-in", "FX-Mechanics", "Synthesizer distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("lorenz", "FX-Mechanics", "Synthesizer distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("modaldish", "FX-Mechanics", "Synthesizer distributed as Linux vst3 bundles."),
						genericArchivePackage("monique-monosynth", "Surge Synth Team", "Synthesizer distributed as Linux vst3, clap bundles."),
						genericArchivePackage("tetraop", "TiagoLr", "Synthesizer distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("granularencoder", "IEM", "Synthesizer available from the developer's website."),
						genericArchivePackage("setbfree", "x42", "Synthesizer available from the developer's website."),
					},
				},
				{
					ID:          "commercial-instruments",
					Name:        "Commercial Instruments",
					Description: "Commercial Linux instrument plugins installed into user-local plugin paths.",
					Packages: []*Package{
						genericArchivePackage("tal-j8x", "TAL Software", "Jupiter-8-inspired synth plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-pha", "TAL Software", "Alpha Juno-inspired synth plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-j-8", "TAL Software", "Jupiter-8 emulation distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-u-no-lx-v2", "TAL Software", "Juno-60-inspired synth plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-bassline-101", "TAL Software", "SH-101-inspired bass synth distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-mod", "TAL Software", "Virtual analog synth distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("zebralette", "u-he", "Synthesizer available from the developer's website."),
						{
							ID:          "podolski",
							Name:        "Podolski",
							Vendor:      "u-he",
							Summary:     "Synthesizer available from the developer's website.",
							Description: "Downloads the upstream u-he archive and installs the product data under ~/.u-he with a synthesized VST3 bundle and VST2 symlink, mirroring the upstream install.sh layout.",
							Notes: []string{
								"Does not require sudo.",
								"u-he freeware ships VST3 and VST2 targets only (no CLAP).",
								"Installed as user-local plugins so it works cleanly on immutable systems.",
							},
							Links: linkForID("podolski"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/manifests/podolski.txt",
								".vst3/u-he/Podolski.vst3",
								".vst/u-he/Podolski.64.so",
								".u-he/Podolski",
							},
							InstallActions: []Action{
								{Title: "Install Podolski", Exec: script("install-u-he.sh", "podolski", "https://dl.u-he.com/releases/Podolski_123_12092_Linux.tar.xz", "Podolski")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Podolski", Exec: script("uninstall-u-he.sh", "podolski", "Podolski")},
							},
						},
						{
							ID:          "triple-cheese",
							Name:        "Triple Cheese",
							Vendor:      "u-he",
							Summary:     "Synthesizer available from the developer's website.",
							Description: "Downloads the upstream u-he archive and installs the product data under ~/.u-he with a synthesized VST3 bundle and VST2 symlink, mirroring the upstream install.sh layout.",
							Notes: []string{
								"Does not require sudo.",
								"u-he freeware ships VST3 and VST2 targets only (no CLAP).",
								"Installed as user-local plugins so it works cleanly on immutable systems.",
							},
							Links: linkForID("triple-cheese"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/manifests/triple-cheese.txt",
								".vst3/u-he/TripleCheese.vst3",
								".vst/u-he/TripleCheese.64.so",
								".u-he/TripleCheese",
							},
							InstallActions: []Action{
								{Title: "Install Triple Cheese", Exec: script("install-u-he.sh", "triple-cheese", "https://dl.u-he.com/releases/TripleCheese_13_12092_Linux.tar.xz", "TripleCheese")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Triple Cheese", Exec: script("uninstall-u-he.sh", "triple-cheese", "TripleCheese")},
							},
						},
						genericArchivePackage("tyrelln6", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("bass-drop", "Ablaze", "Synthesizer available from the developer's website."),
						genericArchivePackage("snare-bomb", "Ablaze", "Synthesizer available from the developer's website."),
						genericArchivePackage("cetone333", "AnClark", "Synthesizer available from the developer's website."),
						genericArchivePackage("cetonesynthlight", "AnClark", "Synthesizer available from the developer's website."),
						genericArchivePackage("minaton-xt", "AnClark", "Synthesizer available from the developer's website."),
						genericArchivePackage("exc-te-cymbal", "C.H.A.I.R.", "Synthesizer available from the developer's website."),
						genericArchivePackage("exc-te-snare-drum", "C.H.A.I.R.", "Synthesizer available from the developer's website."),
						genericArchivePackage("pivot-lite", "Fors", "Synthesizer available from the developer's website."),
						genericArchivePackage("junior-lite", "Fors", "Synthesizer available from the developer's website."),
						genericArchivePackage("gsinth", "GVST", "Synthesizer available from the developer's website."),
						genericArchivePackage("gsinth2", "GVST", "Synthesizer available from the developer's website."),
						genericArchivePackage("vstsid", "igorski", "Synthesizer available from the developer's website."),
						genericArchivePackage("reecer", "Kreuzberg Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("studiohum", "MousePlugins", "Synthesizer available from the developer's website."),
						genericArchivePackage("x-or", "MousePlugins", "Synthesizer available from the developer's website."),
						genericArchivePackage("integrate", "Nakst", "Synthesizer available from the developer's website."),
						genericArchivePackage("apricot", "Nakst", "Synthesizer available from the developer's website."),
						genericArchivePackage("fluctus", "Nakst", "Synthesizer available from the developer's website."),
						genericArchivePackage("regency", "Nakst", "Synthesizer available from the developer's website."),
						genericArchivePackage("extrabold", "Nakst", "Synthesizer available from the developer's website."),
						genericArchivePackage("sforzando", "Plogue", "Synthesizer available from the developer's website."),
						genericArchivePackage("identity", "SocaLabs", "Synthesizer available from the developer's website."),
						genericArchivePackage("tal-u-no-lx", "TAL Software", "Synthesizer available from the developer's website."),
						genericArchivePackage("hive-2", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("diva", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("zebra-legacy", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("repro-1-repro-5", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("bazille", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("ace", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("beatzille", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("bazillecm", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("zebracm", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("filterscape", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("zebralette-3", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("zebra-3", "u-he", "Synthesizer available from the developer's website."),
						genericArchivePackage("aether-drift", "Uryan Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("elysa-morph", "Uryan Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("nythera-corda", "Uryan Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("vaelyra-stryn", "Uryan Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("waelar", "Uryan Audio", "Synthesizer available from the developer's website."),
						genericArchivePackage("vst-speek", "Wavosaur", "Synthesizer available from the developer's website."),
						genericArchivePackage("charlatan", "BlauKraut Engineering", "Synthesizer available from the developer's website."),
					},
				},
				{
					ID:          "samplers-and-players",
					Name:        "Samplers & Players",
					Description: "Sample playback tools that round out the base system.",
					Packages: []*Package{
						{
							ID:          "decent-sampler",
							Name:        "Decent Sampler",
							Vendor:      "Decent Samples",
							Summary:     "Lightweight standalone and plugin sample player.",
							Description: "Downloads the static Decent Sampler bundle and installs the standalone binary plus VST and VST3 targets into /usr/local.",
							Notes: []string{
								"Requires sudo because it writes into /usr/local.",
								"This replaces the previous image-baked Decent Sampler install path.",
							},
							Links: linkForID("decent-sampler"),
							InstalledMarkers: []string{
								"/usr/local/bin/DecentSampler",
								"/usr/local/lib64/vst3/DecentSampler.vst3",
							},
							InstallActions: []Action{
								{Title: "Install Decent Sampler", Exec: sudoScript("install-decent-sampler.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Decent Sampler", Exec: sudoScript("uninstall-decent-sampler.sh")},
							},
						},
						{
							ID:          "samplv1",
							Name:        "Samplv1",
							Vendor:      "rncbc",
							Summary:     "Sample-based instrument built from source into ~/.local.",
							Description: "Downloads the current Samplv1 source archive, builds it locally, and installs its binary and plugin bundles into the current user's ~/.local tree.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so make and the required development libraries must already be available.",
							},
							Links: linkForID("samplv1"),
							InstalledMarkers: []string{
								".local/lib/lv2/samplv1.lv2",
								".local/bin/samplv1",
							},
							InstallActions: []Action{
								{Title: "Install Samplv1", Exec: sourceInstall("samplv1")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Samplv1", Exec: sourceUninstall("samplv1", "Samplv1")},
							},
						},
						genericArchivePackage("looper-pedal", "rbmannchued", "Looper plugin distributed as a Linux LV2 bundle."),
						genericArchivePackage("loopino-clap", "brummer10", "Creative audio sampler with drag-and-drop loop loading, trim, and export, distributed as a Linux CLAP plugin."),
						genericArchivePackage("ami-sampler", "astriiddev", "Amiga-style tracker sampler with 8-bit/16-bit playback and vintage character, distributed as a Linux LV2 and VST3 archive. Requires `7z` or `bsdtar` to extract the upstream `.7z` archive."),
						genericArchivePackage("just-a-sample", "BOBONA", "Lightweight drum sample player with choke groups and humanize controls, distributed as a Linux VST3 archive."),
						genericArchivePackage("loopino-vst2", "brummer10", "Creative audio sampler with drag-and-drop loop loading, trim, and export, distributed as a Linux VST2 plugin."),
						genericArchivePackage("tal-sampler", "TAL Software", "Analog-modeled sampler instrument distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("jali", "hergezod", "Physical-modeling VST3 instrument inspired by the Malian kora, distributed as a Linux VST3 archive."),
						genericArchivePackage("grni", "FRCTL Audio", "Sampler available from the developer's website."),
						genericArchivePackage("sitala", "Decomposer", "Sampler available from the developer's website."),
						genericArchivePackage("tx16wx", "CWITEC AB", "Sampler available from the developer's website."),
					},
				},
				{
					ID:          "drums-and-percussion",
					Name:        "Drums & Percussion",
					Description: "Drum machines, drum instruments, and groove-oriented tools.",
					Packages: []*Package{
						genericArchivePackage("jdrummer", "jmantra", "Drum instrument distributed as a Linux VST3 archive."),
						{
							ID:          "drumkv1",
							Name:        "Drumkv1",
							Vendor:      "rncbc",
							Summary:     "Drum sampler instrument built from source into ~/.local.",
							Description: "Downloads the current Drumkv1 source archive, builds it locally, and installs its binary and plugin bundles into the current user's ~/.local tree.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so make and the required development libraries must already be available.",
							},
							Links: linkForID("drumkv1"),
							InstalledMarkers: []string{
								".local/lib/lv2/drumkv1.lv2",
								".local/bin/drumkv1",
							},
							InstallActions: []Action{
								{Title: "Install Drumkv1", Exec: sourceInstall("drumkv1")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Drumkv1", Exec: sourceUninstall("drumkv1", "Drumkv1")},
							},
						},
						genericArchivePackage("drum-locker", "Audio Assault", "Drum and groove production plugin installed from the official Linux archive."),
						genericArchivePackage("avl-drumkits", "x42", "AVL Drumkits sample-player plugin distributed as a Linux LV2 bundle."),
						genericArchivePackage("tal-drum", "TAL Software", "Drum instrument distributed as Linux CLAP, VST3, and VST2 targets."),
						{
							ID:          "drumlabooh",
							Name:        "Drumlabooh",
							Vendor:      "Petr Semiletov",
							Summary:     "Drum instrument with Hydrogen, Drumlabooh/Drumrox, and SFZ kit support.",
							Description: "Downloads the pinned Drumlabooh LV2 and VST3 plugin ZIPs plus drum_sklad kits, then installs them into the current user's plugin and kit directories.",
							Notes: []string{
								"Does not require sudo.",
								"Uses a Caracal wrapper around the upstream net-installer flow so it avoids root and records uninstall paths.",
							},
							Links: linkForID("drumlabooh"),
							InstalledMarkers: []string{
								".lv2/drumlabooh.lv2",
								".lv2/drumlabooh-multi.lv2",
								".vst3/drumlabooh.vst3",
								".vst3/drumlabooh-multi.vst3",
								"drum_sklad",
							},
							InstallActions: []Action{
								{Title: "Install Drumlabooh", Exec: script("install-drumlabooh.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Drumlabooh", Exec: script("uninstall-drumlabooh.sh")},
							},
						},
						genericArchivePackage("drum-groove-pro", "InToEtherion", "Drum performance plugin distributed as a Linux VST3 archive."),
						genericArchivePackage("black-widow-drums", "odoare", "Drum instrument packaged as a Linux VST3 bundle."),
					},
				},
			},
		},
		{
			ID:          "effects",
			Name:        "Effects",
			Description: "Optional processor installs grouped by what they do instead of by brand.",
			Accent:      "#34d399",
			Subcategories: []*Subcategory{
				{
					ID:          "amp-and-guitar",
					Name:        "Amp & Guitar",
					Description: "Amp sims, pedalboards, and guitar-focused processors.",
					Packages: []*Package{
						genericArchivePackage("amp-locker", "Audio Assault", "Amp sim platform installed from the official Linux archive."),
						alienDebPackage("byod", "Chowdhury DSP", "Modular pedalboard and amp chain plugin distributed as a Linux Debian package."),
						{
							ID:          "neural-amp-model",
							Name:        "Neural Amp Modeler",
							Vendor:      "Mike Oliphant",
							Summary:     "Neural-amp-model LV2 build distributed as a Linux archive.",
							Description: "Downloads the upstream Linux archive and installs the contained LV2 bundle into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"The archive bundle naming is inconsistent upstream, so uninstall uses a safe wildcard cleanup path.",
							},
							Links: linkForID("neural-amp-model"),
							InstalledMarkers: []string{
								".lv2/neural_amp_modeler.lv2",
							},
							InstallActions: []Action{
								{Title: "Install Neural Amp Modeler", Exec: archiveInstall("neural-amp-model")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Neural Amp Modeler", Exec: script("uninstall-neural-amp-model.sh")},
							},
						},
						{
							ID:          "aida-x",
							Name:        "AIDA-X",
							Vendor:      "AidaDSP",
							Summary:     "Amp capture and guitar processing plugin distributed as a Linux archive.",
							Description: "Downloads the upstream Linux archive and installs the contained CLAP, VST3, and LV2 bundles into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"Installed as a user-local plugin so it works cleanly on immutable systems.",
							},
							Links: linkForID("aida-x"),
							InstalledMarkers: []string{
								".clap/AIDA-X.clap",
								".vst3/AIDA-X.vst3",
								".lv2/AIDA-X.lv2",
							},
							InstallActions: []Action{
								{Title: "Install AIDA-X", Exec: archiveInstall("aida-x")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall AIDA-X", Exec: archiveUninstall("aida-x")},
							},
						},
						genericArchivePackage("neampmod-the-tweed-clap", "danielwray", "Tweed-style amp sim distributed as a direct Linux CLAP download."),
						genericArchivePackage("chow-centaur", "Chowdhury DSP", "Klon-style overdrive pedal distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("ratatouille", "brummer10", "Neural model and impulse response mixer distributed as a Linux LV2 bundle."),
						{
							ID:          "tone-3000",
							Name:        "Tone3000",
							Vendor:      "Tone3000",
							Summary:     "Plug in and play the world's largest library of Neural Amp Modeler (NAM) captures and impulse responses of amps, pedals, rigs, cabs and more.",
							Description: "Downloads the upstream Linux tarball and installs the VST3, LV2, and CLAP plugins, standalone app, desktop entry, and factory presets into user-local directories.",
							Notes: []string{
								"Does not require sudo.",
								"Installed as user-local plugins and app so it works cleanly on immutable systems.",
								"Requires WebKitGTK at runtime (the plugin UI renders black without it).",
							},
							Links: linkForID("tone-3000"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/manifests/tone-3000.txt",
								".vst3/Tone3000.vst3",
								".lv2/Tone3000.lv2",
								".clap/Tone3000.clap",
								".local/bin/TONE3000",
								".local/share/applications/tone3000.desktop",
							},
							InstallActions: []Action{
								{Title: "Install Tone3000", Exec: script("install-tone3000.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Tone3000", Exec: script("uninstall-tone3000.sh")},
							},
						},
						genericArchivePackage("guitarix", "brummer10", "Open-source guitar amp and effect rack distributed as a Linux LV2 bundle."),
						genericArchivePackage("neuralrack", "brummer10", "Neural amp modeler rack distributed as a Linux CLAP archive."),
						genericArchivePackage("the-victor", "danielwray", "Fender Champ 5C1-style amp sim distributed as a direct Linux CLAP download."),
						alienDebPackage("ts-m1n3", "GuitarML", "TS-9 Tubescreamer-style overdrive plugin distributed as a Linux Debian package."),
						alienDebPackage("chameleon", "GuitarML", "Neural vintage amp-head plugin with three distinct sounds."),
						alienDebPackage("smartamp", "GuitarML", "Machine-learning guitar amp plugin for tube amplifier tones."),
						alienDebPackage("smartpedal", "GuitarML", "Neural guitar pedal plugin compatible with PedalNetRT models."),
						alienDebPackage("proteus", "GuitarML", "GuitarML capture plugin focused on lower CPU use while preserving capture quality."),
						alienDebPackage("epochamp", "GuitarML", "Amp-modeling plugin for realistic guitar tones."),
						alienDebPackage("neuralpi", "GuitarML", "Neural amp and pedal emulation plugin based on the NeuralPi project."),
						alienDebPackage("the-prince", "GuitarML", "Transparent-overdrive-style pedal plugin cloned with neural networks."),
						genericArchivePackage("fire", "jerryuhoo", "Multi-stage distortion/saturation plugin distributed as a Linux CLAP and VST3 archive."),
						genericArchivePackage("peakeater", "vvvar", "Peak-shaping distortion and transient designer distributed as Linux CLAP, LV2, and VST3 bundles."),
						genericArchivePackage("plasma", "Dimethoxy", "Aggressive distortion pedal with wavefolding and clipping stages, distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("setekh", "fullfxmedia", "Multi-stage distortion pedal with EQ and gain controls, distributed as a Linux CLAP bundle."),
						genericArchivePackage("noamp-low-rider-di", "tehguitarist", "Circuit-accurate, revision-switchable bass DI/preamp modeled from three reverse-engineered generations of the Tech 21 SansAmp Bass Driver DI, distributed as a Linux VST3 archive."),
						genericArchivePackage("obsidian-b7000", "tehguitarist", "Circuit-accurate bass overdrive/DI preamp modeled from the schematic of a Darkglass B7K Ultra, distributed as a Linux VST3 archive."),
						genericArchivePackage("str-x", "Arboreal Audio", "Amp and cabinet processor distributed as Linux vst, vst3, clap bundles."),
						genericArchivePackage("lupex", "Mauro Cosentino", "Pedal-style processor distributed as Linux vst3 bundles."),
						genericArchivePackage("gjalla", "Sognevo", "Amp and cabinet processor distributed as Linux vst3, clap bundles."),
						genericArchivePackage("altar", "iamlamprey", "Amp and cabinet processor distributed as Linux vst3 bundles."),
						genericArchivePackage("ampforge", "Atakan Unsever", "Amp and cabinet processor distributed as Linux vst3, clap, lv2 bundles."),
						genericArchivePackage("nam-plug", "Fabio Lima", "Neural amp loader plugin distributed as a Linux archive (needs zstd or bsdtar to unpack the .tar.zst payload)."),
						genericArchivePackage("berry-amp", "Audio Assault", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("duality-ex", "Audio Assault", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("snapshot-player", "Audio Assault", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("neurontube-debut", "audiosingularity", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("tubepreamp", "DDMF", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("gmonobass", "GVST", "Bass processor available from the developer's website."),
						genericArchivePackage("the-comet-tail", "StompTones", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("the-void-dweller", "StompTones", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("tl-bassdrive", "ToneLib", "Overdrive available from the developer's website."),
						genericArchivePackage("tl-tubewarmth", "ToneLib", "Overdrive available from the developer's website."),
						genericArchivePackage("jigsaw", "Tweakbench", "Guitar processor available from the developer's website."),
						genericArchivePackage("evergreenbit-crusher", "Warmth", "Overdrive available from the developer's website."),
						genericArchivePackage("springs", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("distb", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("ampb", "yimrakhee", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("ampg", "yimrakhee", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("fuzzb", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("letsdist", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("smallmuffin", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("crushfuzz", "yimrakhee", "Pedal-style processor available from the developer's website."),
						genericArchivePackage("numa-player", "Studiologic", "Amp and cabinet processor available from the developer's website."),
						genericArchivePackage("the-great-escape", "Musical Entropy", "Pedal-style processor available from the developer's website."),
					},
				},
				{
					ID:          "mixing-and-channel-strip",
					Name:        "Mixing & Channel Strip",
					Description: "Mix-focused processors and channel-strip style tools.",
					Packages: []*Package{
						genericArchivePackage("mix-locker", "Audio Assault", "Channel-strip and mix processing platform installed from the official Linux archive."),
						genericArchivePackage("acmt-plugin-suite", "ACMT", "Commercial analogue-modeled plugin suite available from the upstream Linux download page."),
						genericArchivePackage("the-trick", "Mouse Plugins", "Focused EQ processor distributed as a Linux VST3 archive."),
						genericArchivePackage("polarity", "Polarity", "Spectral compressor plugin packaged with CLAP and VST3 targets."),
						genericArchivePackage("nine-strip", "blablack", "Channel-strip processor distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("lufs-meter", "DISTRHO Ports", "Loudness metering plugin distributed as a Linux LV2 bundle."),
						genericArchivePackage("luftikus", "DISTRHO Ports", "Analog-inspired EQ distributed as a Linux LV2 bundle."),
						genericArchivePackage("zl-compressor", "ZL Audio", "Open-source compressor plugin distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("zl-equalizer", "ZL Audio", "Open-source equalizer plugin distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("4k-eq", "dusk audio", "EQ processor distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("multi-comp", "dusk audio", "Compressor distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("multi-q", "dusk audio", "Surgical EQ distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("tal-eq", "TAL Software", "Commercial equalizer plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tdr-infrasonic", "Tokyo Dawn Labs", "Specialized filter with minimum and mixed phase modes, variable slope control, dry mix, and filtering loss compensation."),
						genericArchivePackage("tdr-elliptical", "Tokyo Dawn Labs", "Low-frequency stereo-width control using elliptical filtering on the stereo difference channel."),
						genericArchivePackage("tdr-ultrasonic", "Tokyo Dawn Labs", "Filter designed to control ultrasonic content in oversampled recording, processing, and playback chains."),
						genericArchivePackage("tdr-arbiter", "Tokyo Dawn Labs", "Frequency-specific spectral balancer for mixing, restoration, and mastering workflows."),
						genericArchivePackage("tdr-limiter6-ge", "Tokyo Dawn Labs", "Modern dynamics compression and limiting toolkit with six specialized reorderable modules."),
						genericArchivePackage("tdr-prism", "Tokyo Dawn Labs", "Frequency analyzer focused on human audio perception with straightforward configuration."),
						genericArchivePackage("wstd-mseq", "Wasted Audio", "Pay-what-you-want 3-band mid/side EQ processor available from the upstream site."),
						genericArchivePackage("legend-channel", "PAA Audio", "One strip modeled at the circuit level — mic pre, filters, 4-band EQ, compressor, and gate."),
						genericArchivePackage("na-glue-comp", "PAA Audio", "Stereo bus compressor built on a classic British VCA topology with transformer saturation."),
						genericArchivePackage("tonesmifteq", "Hermann", "Modern 12-band parametric equalizer with FFT convolution and zero-latency biquad engines."),
						genericArchivePackage("apu-loudness-meter", "APU Software", "Real-time loudness meter supporting multiple measurement types simultaneously."),
						genericArchivePackage("apu-loudness-leveler", "APU Software", "Real-time volume leveler designed to keep audio within your target loudness range."),
						genericArchivePackage("apu-loudness-compressor", "APU Software", "Real-time compressor supporting a variety of loudness types and advanced features."),
						genericArchivePackage("apu-loudness-limiter", "APU Software", "Real-time limiter supporting multiple loudness measurement types simultaneously."),
						genericArchivePackage("lamb", "magnetophon", "Lookahead compressor/limiter distributed as a Linux CLAP and VST3 archive."),
						genericArchivePackage("squeezer", "mzuther", "Flexible general-purpose audio compressor distributed as a Linux VST2 archive."),
						genericArchivePackage("ross-vu", "Rick Rossetti", "Needle VU meter with measured ballistics and 4x oversampled true peak, distributed as Linux CLAP, VST3, and LV2 bundles."),
						genericArchivePackage("open-audio-analyzer", "JonasGrunau", "Free and open-source loudness and spectrum analyzer for desktop and tablets, distributed as a Linux VST3 bundle."),
						genericArchivePackage("socalabs-compressor", "SocaLabs", "Compressor distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-gate", "SocaLabs", "Gate/expander distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-limiter", "SocaLabs", "Limiter distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("versatile-compressor", "AP Mastering", "Compressor distributed as Linux vst3 bundles."),
						genericArchivePackage("wolf-spectrum", "Wolf Plugins", "Analyzer distributed as Linux lv2 bundles."),
						genericArchivePackage("zl-spectrum-equalizer", "ZL Audio", "Equalizer distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("scrollscope", "Ardura", "Analyzer distributed as Linux clap, vst3, vst bundles."),
						genericArchivePackage("subhoofer", "Ardura", "Saturation processor distributed as Linux clap, vst3, vst bundles."),
						genericArchivePackage("kholors-station", "Quentin Faidide", "Analyzer distributed as Linux vst3 bundles."),
						genericArchivePackage("consolex2", "Airwindows", "Effect distributed as Linux clap, vst3, lv2 bundles."),
						genericArchivePackage("ctag-dynamic-range-compressor", "p-hlp", "Compressor distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("zerolimit", "Jun Murakami", "Limiter distributed as Linux vst3, lv2, clap bundles."),
						genericArchivePackage("tinyvu", "Jun Murakami", "Analyzer distributed as Linux vst3, lv2, clap bundles."),
						genericArchivePackage("wayq", "Way Music", "Equalizer distributed as Linux vst3, clap bundles."),
						genericArchivePackage("s-m-exoscope", "Matthijs Hollemans", "Analyzer distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("gala", "Sognevo", "Gate/expander distributed as Linux vst3, clap bundles."),
						genericArchivePackage("abc-ear-trainer", "bogggare567", "Equalizer distributed as Linux vst3 bundles."),
						genericArchivePackage("freeeq8", "GareBear99", "Equalizer distributed as Linux vst3 bundles."),
						genericArchivePackage("wetcompressor", "WET VST", "Compressor distributed as Linux vst3 bundles."),
						genericArchivePackage("weteq", "WET VST", "Equalizer distributed as Linux vst3 bundles."),
						genericArchivePackage("rhyga", "FX-Mechanics", "Gate/expander distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("booster", "Ablaze", "Limiter available from the developer's website."),
						genericArchivePackage("acm210-graphical-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm210x1-graphical-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm-2a-program-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm-5a-mid-range-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm500-channel-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm500a-console-channel-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm70-vintage-limiter", "ACMT", "Limiter available from the developer's website."),
						genericArchivePackage("acm510-channel-compressor", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("acm510a-console-channel-dynamics", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("acm70sa-vintage-limiter", "ACMT", "Limiter available from the developer's website."),
						genericArchivePackage("acm-2sa-vintage-program-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm-5sa-vintage-mid-range-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm500x1-channel-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm500xa-console-channel-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm500xb-console-channel-eq", "ACMT", "Equalizer available from the developer's website."),
						genericArchivePackage("acm510x1-channel-compressor", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("acm510xa-console-channel-dynamics", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("acm520x1-stereo-bus-compressor", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("acm76sa-vintage-fet-compressor", "ACMT", "Compressor available from the developer's website."),
						genericArchivePackage("compez", "AnClark", "Compressor available from the developer's website."),
						genericArchivePackage("saturation", "AP Mastering", "Saturation processor available from the developer's website."),
						genericArchivePackage("saturation-reverser", "AP Mastering", "Saturation processor available from the developer's website."),
						genericArchivePackage("apu-spectrum-analyzer", "APU Software", "Analyzer available from the developer's website."),
						genericArchivePackage("atkspeechlimiter", "atkAudio", "Limiter available from the developer's website."),
						genericArchivePackage("iq-505", "Audio Assault", "Equalizer available from the developer's website."),
						genericArchivePackage("xctr", "Audio Assault", "Saturation processor available from the developer's website."),
						genericArchivePackage("channel551", "Audio Assault", "Effect available from the developer's website."),
						genericArchivePackage("equalizer551", "Audio Assault", "Equalizer available from the developer's website."),
						genericArchivePackage("compressor551", "Audio Assault", "Compressor available from the developer's website."),
						genericArchivePackage("head-crusher", "Audio Assault", "Saturation processor available from the developer's website."),
						genericArchivePackage("rm-2", "Audio Assault", "Effect available from the developer's website."),
						genericArchivePackage("evil-otto", "Audio Damage", "Compressor available from the developer's website."),
						genericArchivePackage("roughrider3", "Audio Damage", "Compressor available from the developer's website."),
						genericArchivePackage("blindfold-eq", "AudioThing", "Equalizer available from the developer's website."),
						genericArchivePackage("big-max-zero", "Big Man Labs", "Limiter available from the developer's website."),
						genericArchivePackage("occularscope", "Bom Shanka Machines", "Analyzer available from the developer's website."),
						genericArchivePackage("pop-sound-shaper", "Cut Through Recordings", "Compressor available from the developer's website."),
						genericArchivePackage("tiny-caterpillar", "Darkpalace Studio", "Equalizer available from the developer's website."),
						genericArchivePackage("iieq", "DDMF", "Equalizer available from the developer's website."),
						genericArchivePackage("coloureq", "DDMF", "Equalizer available from the developer's website."),
						genericArchivePackage("gcomp", "GVST", "Compressor available from the developer's website."),
						genericArchivePackage("gcomp2", "GVST", "Compressor available from the developer's website."),
						genericArchivePackage("ggate", "GVST", "Gate/expander available from the developer's website."),
						genericArchivePackage("gmax", "GVST", "Limiter available from the developer's website."),
						genericArchivePackage("gmulti", "GVST", "Compressor available from the developer's website."),
						genericArchivePackage("gtune", "GVST", "Analyzer available from the developer's website."),
						genericArchivePackage("multibandcompressor", "IEM", "Compressor available from the developer's website."),
						genericArchivePackage("energyvisualizer", "IEM", "Analyzer available from the developer's website."),
						genericArchivePackage("darvaza", "igorski", "Gate/expander available from the developer's website."),
						genericArchivePackage("magnavalve", "Insert Audio", "Saturation processor available from the developer's website."),
						genericArchivePackage("battle-compressor", "JoaCHIP", "Compressor available from the developer's website."),
						genericArchivePackage("hyperion-eq", "JoaCHIP", "Equalizer available from the developer's website."),
						genericArchivePackage("quick-meter", "JoaCHIP", "Analyzer available from the developer's website."),
						genericArchivePackage("podcast-helper", "JoaCHIP", "Compressor available from the developer's website."),
						genericArchivePackage("darkq-free", "Maniac Audio", "Equalizer available from the developer's website."),
						genericArchivePackage("tight-low-end", "MANNIX²", "Compressor available from the developer's website."),
						genericArchivePackage("super-saturator", "MANNIX²", "Saturation processor available from the developer's website."),
						genericArchivePackage("quick-chain", "MANNIX²", "Compressor available from the developer's website."),
						genericArchivePackage("violet-crown", "M Media Audio", "Equalizer available from the developer's website."),
						genericArchivePackage("volume-dealer", "M Media Audio", "Limiter available from the developer's website."),
						genericArchivePackage("mastino-60", "MousePlugins", "Compressor available from the developer's website."),
						genericArchivePackage("hysteresisshaper", "MousePlugins", "Saturation processor available from the developer's website."),
						genericArchivePackage("deepfryer", "MousePlugins", "Saturation processor available from the developer's website."),
						genericArchivePackage("glassbreaker-eq", "MousePlugins", "Equalizer available from the developer's website."),
						genericArchivePackage("smith-island-eq", "MousePlugins", "Equalizer available from the developer's website."),
						genericArchivePackage("cambridge-channel-strip", "MousePlugins", "Equalizer available from the developer's website."),
						genericArchivePackage("cambridge-bus-compressor", "MousePlugins", "Compressor available from the developer's website."),
						genericArchivePackage("american-fet", "PAA Audio", "Compressor available from the developer's website."),
						genericArchivePackage("polarity-md", "Polarity", "Compressor available from the developer's website."),
						genericArchivePackage("polarity-glue", "Polarity", "Compressor available from the developer's website."),
						genericArchivePackage("yamatube-free", "Smao Lab", "Equalizer available from the developer's website."),
						genericArchivePackage("akira-tube-free", "Smao Lab", "Equalizer available from the developer's website."),
						genericArchivePackage("bitter", "Stillwell Audio", "Analyzer available from the developer's website."),
						genericArchivePackage("vla-one-voice-levelling-amplifier", "Studio9 Plugins", "Compressor available from the developer's website."),
						genericArchivePackage("g-bus-compressor", "Studio9 Plugins", "Compressor available from the developer's website."),
						genericArchivePackage("crest-factor-9", "Studio9 Plugins", "Limiter available from the developer's website."),
						genericArchivePackage("goniometer", "Toneboosters", "Analyzer available from the developer's website."),
						genericArchivePackage("spectrogram", "Toneboosters", "Analyzer available from the developer's website."),
						genericArchivePackage("tl-easycomp", "ToneLib", "Compressor available from the developer's website."),
						genericArchivePackage("tl-baxeq", "ToneLib", "Equalizer available from the developer's website."),
						genericArchivePackage("presswerk", "u-he", "Compressor available from the developer's website."),
						genericArchivePackage("satin", "u-he", "Saturation processor available from the developer's website."),
						genericArchivePackage("digital-peak-limiter", "x42", "Limiter available from the developer's website."),
						genericArchivePackage("compressor-2", "x42", "Compressor available from the developer's website."),
						genericArchivePackage("meter-collection", "x42", "Analyzer available from the developer's website."),
						genericArchivePackage("equalizer", "x42", "Equalizer available from the developer's website."),
						genericArchivePackage("instrument-tuner", "x42", "Analyzer available from the developer's website."),
						genericArchivePackage("oscilloscope", "x42", "Analyzer available from the developer's website."),
						genericArchivePackage("spectr", "x42", "Analyzer available from the developer's website."),
						{
							ID:          "curvessor",
							Name:        "Curvessor",
							Vendor:      "unevens",
							Summary:     "Compressor/limiter with tube character, built from source as user-local CLAP and VST3 plugins.",
							Description: "Downloads the upstream Curvessor master branch source, extracts it, runs cmake + make, and installs the resulting CLAP and VST3 plugin bundles into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"Builds from source, so git, make, cmake, and a working native build toolchain (gcc, g++) are required on the target system.",
								"On atomic Caracal images this install will fail (no compiler available) until a build toolchain is added to the runtime image — same constraint as Loopino. See install-loopino.sh for the deprecation note pattern.",
							},
							Links: linkForID("curvessor"),
							InstallActions: []Action{
								{Title: "Install Curvessor", Exec: sourceInstall("curvessor")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Curvessor", Exec: sourceUninstall("curvessor", "Curvessor")},
							},
						},
						genericArchivePackage("valentine", "tote-bag-labs", "Compressor/limiter focused on clean transient response, distributed as a Linux VST3, LV2, and CLAP archive."),
						genericArchivePackage("zerocomp", "Jun-Murakami", "Zero-latency compressor with feedback topology, distributed as a Linux VST3, LV2, and CLAP archive."),
						genericArchivePackage("zeroeq", "Jun-Murakami", "Linear-phase mastering equalizer with TPDF dithering, distributed as a Linux VST3, LV2, and CLAP archive."),
					},
				},
				{
					ID:          "reverb-and-spatial",
					Name:        "Time & Spatial",
					Description: "Reverbs, delays, modulation, and spatial processors.",
					Packages: []*Package{
						{
							ID:          "dragonfly",
							Name:        "Dragonfly Reverb",
							Vendor:      "Michael Willis",
							Summary:     "Open-source reverb suite distributed as Linux plugin bundles.",
							Description: "Downloads the upstream Linux archive and installs the contained CLAP, VST3, and LV2 bundles into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"The suite ships multiple Dragonfly bundles, so uninstall uses wildcard cleanup across the supported plugin directories.",
							},
							Links: linkForID("dragonfly"),
							InstalledMarkers: []string{
								".clap/Dragonfly*.clap",
								".vst3/Dragonfly*.vst3",
								".lv2/Dragonfly*.lv2",
							},
							InstallActions: []Action{
								{Title: "Install Dragonfly Reverb", Exec: archiveInstall("dragonfly")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Dragonfly Reverb", Exec: script("uninstall-dragonfly.sh")},
							},
						},
						genericArchivePackage("klangfalter", "DISTRHO Ports", "Convolution processor distributed as a Linux LV2 bundle."),
						genericArchivePackage("mverb", "DISTRHO", "Studio reverb distributed as a Linux LV2 bundle."),
						genericArchivePackage("pitched-delay", "DISTRHO Ports", "Pitch-shifting delay processor distributed as a Linux LV2 bundle."),
						alienDebPackage("chow-phaser", "Chowdhury DSP", "Phaser effect distributed as a Linux Debian package."),
						genericArchivePackage("room-reverb", "ElephantDSP", "Room reverb plugin distributed as Linux CLAP, LV2, and VST3 bundles."),
						genericArchivePackage("del2", "magnetophon", "Delay processor distributed as Linux VST3 and CLAP bundles."),
						alienDebPackage("chow-matrix", "Chowdhury DSP", "Feedback-delay network plugin distributed as a Linux Debian package."),
						genericArchivePackage("qdelay", "tiagolr", "Multi-tap delay processor distributed as a Linux VST3 and LV2 archive."),
						genericArchivePackage("sirial", "tiagolr", "Serial-style delay with feedback and modulation, distributed as a Linux VST3 and LV2 archive."),
						genericArchivePackage("time-12", "tiagolr", "Multi-mode delay plugin distributed as a Linux VST3 and LV2 archive."),
						genericArchivePackage("panoramatone", "PilCAki", "Vibrato processor distributed as a Linux VST3 bundle."),
						genericArchivePackage("tentacles", "PilCAki", "Tentacle-inspired vibrato processor available from the project site."),
						genericArchivePackage("aelapse", "smiarx", "Delay and reverb processor distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("tapemachine", "dusk audio", "Tape delay processor distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("duskverb", "dusk audio", "Reverb processor distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("wet-delay", "yonie", "Delay plugin distributed as a Linux VST3 archive."),
						genericArchivePackage("wet-reverb", "yonie", "Reverb plugin distributed as a Linux VST3 archive."),
						genericArchivePackage("tal-g-verb", "TAL Software", "Commercial reverb plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("tal-dub-x", "TAL Software", "Commercial delay plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("dlay-lite", "FRCTL Audio", "A simple free delay — pick a preset, set MIX and WASH, done."),
						genericArchivePackage("dlay", "FRCTL Audio", "One canvas, 64 taps — drag to design, sweep to morph, flip the feedback path through seven character modes."),
						genericArchivePackage("paa-vintage-delay", "PAA Audio", "BBD-modeled analog echo sampled from real hardware."),
						genericArchivePackage("aether", "Dougal-s", "Granular reverb focused on shimmer and atmospheric textures, distributed as a Linux LV2 bundle."),
						genericArchivePackage("cloudreverb", "xunil-cloud", "Algorithmic reverb with modulation and diffusion controls, distributed as a Linux LV2 and VST3 archive."),
						genericArchivePackage("reevr", "tiagolr", "Convolution reverb focused on realistic spaces and impulse-response morphing, distributed as a Linux LV2 and VST3 archive."),
						genericArchivePackage("socalabs-delay", "SocaLabs", "Delay distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-mverb-2020", "SocaLabs", "Reverb distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-sample-delay", "SocaLabs", "Delay distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-simple-verb", "SocaLabs", "Reverb distributed as Linux lv2, vst3, clap bundles."),
						{
							ID:          "protoverb",
							Name:        "Protoverb",
							Vendor:      "u-he",
							Summary:     "Reverb available from the developer's website.",
							Description: "Downloads the upstream u-he archive and installs the product data under ~/.u-he with a synthesized VST3 bundle and VST2 symlink, mirroring the upstream install.sh layout.",
							Notes: []string{
								"Does not require sudo.",
								"u-he freeware ships VST3 and VST2 targets only (no CLAP).",
								"Installed as user-local plugins so it works cleanly on immutable systems.",
							},
							Links: linkForID("protoverb"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/manifests/protoverb.txt",
								".vst3/u-he/Protoverb.vst3",
								".vst/u-he/Protoverb.64.so",
								".u-he/Protoverb",
							},
							InstallActions: []Action{
								{Title: "Install Protoverb", Exec: script("install-u-he.sh", "protoverb", "https://dl.u-he.com/releases/Protoverb_101_12092_Linux.tar.xz", "Protoverb")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Protoverb", Exec: script("uninstall-u-he.sh", "protoverb", "Protoverb")},
							},
						},
						genericArchivePackage("turbo-paco", "ArtV audio", "Reverb distributed as Linux vst3 bundles."),
						genericArchivePackage("vitaliumverb", "Billy Messenger", "Reverb distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("doobie", "DatanoiseTV", "Reverb distributed as Linux vst3, clap bundles."),
						genericArchivePackage("vitalreverb", "ManasWolrd", "Reverb distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("crimson", "Michael Angulo", "Chorus distributed as Linux vst3, clap bundles."),
						genericArchivePackage("microbiome", "dsmaugy", "Delay distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("pulp-fiction", "vivekvjyn", "Delay distributed as Linux vst3 bundles."),
						genericArchivePackage("rs-algorithmic-verb", "reillypascal", "Reverb distributed as Linux vst3 bundles."),
						genericArchivePackage("mango", "FX-Mechanics", "Delay distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("ambirr2", "FX-Mechanics", "Reverb distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("acm530x1-stereo-reverb", "ACMT", "Reverb available from the developer's website."),
						genericArchivePackage("echovibe", "Audio Assault", "Delay available from the developer's website."),
						genericArchivePackage("echoverb", "Audio Assault", "Reverb available from the developer's website."),
						genericArchivePackage("moon-echo", "AudioThing", "Delay available from the developer's website."),
						genericArchivePackage("parrot", "Darkpalace Studio", "Delay available from the developer's website."),
						genericArchivePackage("endless", "DDMF", "Reverb available from the developer's website."),
						genericArchivePackage("sala", "Fors", "Reverb available from the developer's website."),
						genericArchivePackage("swrl-lite", "FRCTL Audio", "Chorus available from the developer's website."),
						genericArchivePackage("swrl", "FRCTL Audio", "Chorus available from the developer's website."),
						genericArchivePackage("aura-lite", "FRCTL Audio", "Reverb available from the developer's website."),
						genericArchivePackage("aura", "FRCTL Audio", "Reverb available from the developer's website."),
						genericArchivePackage("gchorus", "GVST", "Chorus available from the developer's website."),
						genericArchivePackage("gdelay", "GVST", "Delay available from the developer's website."),
						genericArchivePackage("gduckdly", "GVST", "Delay available from the developer's website."),
						genericArchivePackage("grevdly", "GVST", "Delay available from the developer's website."),
						genericArchivePackage("dualdelay", "IEM", "Delay available from the developer's website."),
						genericArchivePackage("roomencoder", "IEM", "Reverb available from the developer's website."),
						genericArchivePackage("delirion", "igorski", "Reverb available from the developer's website."),
						genericArchivePackage("fogpad", "igorski", "Reverb available from the developer's website."),
						genericArchivePackage("rechoir", "igorski", "Delay available from the developer's website."),
						genericArchivePackage("regrader", "igorski", "Delay available from the developer's website."),
						genericArchivePackage("uranus-delay", "JoaCHIP", "Delay available from the developer's website."),
						genericArchivePackage("darkr-free", "Maniac Audio", "Reverb available from the developer's website."),
						genericArchivePackage("flying-chorus-stereo", "SuperflyDSP", "Chorus available from the developer's website."),
						genericArchivePackage("flying-delay", "SuperflyDSP", "Delay available from the developer's website."),
						genericArchivePackage("stereo-flying-tremolo", "SuperflyDSP", "Tremolo available from the developer's website."),
						genericArchivePackage("flying-phaser-stereo", "SuperflyDSP", "Phaser available from the developer's website."),
						genericArchivePackage("flying-reverb", "SuperflyDSP", "Reverb available from the developer's website."),
						genericArchivePackage("tal-reverb-4", "TAL Software", "Reverb available from the developer's website."),
						genericArchivePackage("twangstrom", "u-he", "Reverb available from the developer's website."),
						genericArchivePackage("colour-copy", "u-he", "Delay available from the developer's website."),
						genericArchivePackage("mfm2", "u-he", "Delay available from the developer's website."),
						genericArchivePackage("stripes", "Warmth", "Phaser available from the developer's website."),
						genericArchivePackage("richter", "White Elephant Audio", "Tremolo available from the developer's website."),
						genericArchivePackage("mf-reverb", "Ygg Audio", "Reverb available from the developer's website."),
						genericArchivePackage("s1-chorus-flanger", "Ygg Audio", "Chorus available from the developer's website."),
						genericArchivePackage("spaceship-delay", "Musical Entropy", "Delay available from the developer's website."),
						genericArchivePackage("voyage-voyage", "Musical Entropy", "Reverb available from the developer's website."),
					},
				},
				{
					ID:          "creative-and-utility",
					Name:        "Creative & Utility",
					Description: "Sound-design tools, utilities, and unusual processors.",
					Packages: []*Package{
						genericArchivePackage("noise-repellent", "lucianodato", "Noise-reduction LV2 suite distributed as a Linux archive."),
						genericArchivePackage("easyssp", "DISTRHO Ports", "Visualization utility distributed as a Linux LV2 bundle."),
						genericArchivePackage("stereo-source-separator", "DISTRHO Ports", "Stereo source-separation processor distributed as a Linux LV2 bundle."),
						genericArchivePackage("dpf-plugins", "DISTRHO", "Multi-plugin bundle distributed as a Linux archive with CLAP, VST3, and LV2 targets."),
						genericArchivePackage("arctican-plugins", "DISTRHO Ports", "Utility plugin suite distributed as a Linux LV2 archive."),
						genericArchivePackage("drowaudio-plugins", "DISTRHO Ports", "Plugin suite distributed as a Linux LV2 archive."),
						genericArchivePackage("juced-plugins", "DISTRHO Ports", "Legacy plugin suite distributed as a Linux LV2 archive."),
						genericArchivePackage("ndc-plugins", "DISTRHO", "Creative effect suite distributed as a Linux LV2 archive."),
						genericArchivePackage("tal-plugins", "DISTRHO Ports", "Legacy TAL bundle distributed as a Linux LV2 archive."),
						alienDebPackage("chow-tape-model", "Chowdhury DSP", "Analog tape model distributed as a Linux Debian package."),
						alienDebPackage("chow-multitool", "Chowdhury DSP", "Utility plugin collection distributed as a Linux Debian package."),
						genericArchivePackage("mpe-emulator", "Attila M. Magyar", "MIDI processor for adding MPE-style expression mappings to ordinary controllers."),
						genericArchivePackage("zl-splitter", "ZL Audio", "Open-source splitter plugin distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("tal-dac", "TAL Software", "Commercial lo-fi converter plugin distributed as Linux CLAP, VST3, and VST2 targets."),
						genericArchivePackage("intersect", "tucktuckg00se", "Sample slicer instrument packaged as a VST3 archive."),
						genericArchivePackage("spectrus", "Morphulus", "Multi-effect processor distributed as Linux VST3 and LV2 bundles."),
						genericArchivePackage("warp-core", "Manas World", "Pitch-focused processor distributed as Linux LV2 and VST3 bundles."),
						genericArchivePackage("chord-analyzer", "dusk audio", "Chord analysis plugin distributed as Linux LV2 and VST3 bundles."),
						{
							ID:          "zam-plugins",
							Name:        "Zam Plugin Suite",
							Vendor:      "ZamAudio",
							Summary:     "LV2 effect suite distributed as a Linux archive with multiple plugin bundles.",
							Description: "Downloads the upstream Linux archive and installs the contained LV2 plugin bundles into the current user's plugin directories.",
							Notes: []string{
								"Does not require sudo.",
								"The suite ships multiple LV2 bundles, so uninstall uses wildcard cleanup across the installed Zam plugin directories.",
							},
							Links: linkForID("zam-plugins"),
							InstalledMarkers: []string{
								".lv2/Zam*.lv2",
							},
							InstallActions: []Action{
								{Title: "Install Zam Plugin Suite", Exec: archiveInstall("zam-plugins")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall Zam Plugin Suite", Exec: script("uninstall-zam-plugins.sh")},
							},
						},
						genericArchivePackage("agnarohm-v2", "iraisynn attinom", "Comprehensive multi-effects processor combining over 15 studio-grade effects into a single signal chain."),
						genericArchivePackage("tape56k", "PAA Audio", "One-knob tape saturation that makes every source sound better on instruments, buses, or the master."),
						genericArchivePackage("apu-dynamics-optimizer", "APU Software", "Standalone loudness optimization tool supporting a variety of loudness types and real-time dynamics controls."),
						genericArchivePackage("consolex", "airwindows", "Console-modeling effect suite derived from the Airwindows catalogue, distributed as a Linux CLAP and VST3 archive."),
						genericArchivePackage("gate-12", "tiagolr", "Noise gate and expander with sidechain filtering, distributed as a Linux LV2 and VST3 archive."),
						genericArchivePackage("master-me", "trummerschlunk", "Mastering limiter and loudness maximizer with True Peak limiting, distributed as a Linux CLAP, VST, VST3, LV2, and LADSPA archive."),
						genericArchivePackage("panacea", "consint", "Stereo panning and spatial placement plugin with psychoacoustic mode, distributed as a Linux VST archive."),
						genericArchivePackage("podcast-plugins", "trummerschlunk", "Bundled vocal processing suite tuned for podcasting and voice work, distributed as a Linux CLAP, VST, VST3, LV2, and LADSPA archive."),
						alienDebPackage("retuner", "Kushview", "Tuning and pitch correction plugin distributed as a Linux Debian package."),
						genericArchivePackage("spectral-shift", "trencrumb", "Spectral panning and frequency shifting effect distributed as a Linux CLAP, LV2, and VST3 archive."),
						genericArchivePackage("k-meter", "mzuther", "ITU-R BS.1770-compliant K-weighted loudness meter, distributed as a Linux VST2 archive."),
						genericArchivePackage("stomptuner", "brummer10", "Chromatic tuner pedal for guitar and bass, distributed as a Linux CLAP, LV2, and VST3 archive."),
						genericArchivePackage("solidarp", "SolidFuel", "MIDI arpeggiator with pattern sequencing and chord-aware mode, distributed as a Linux VST3 archive."),
						genericArchivePackage("resonarium-effect", "Gabriel Soule", "Coupled-string waveguide physical modeling effect with MPE support, distributed as a Linux VST3 archive."),
						genericArchivePackage("solidutility", "SolidFuel", "Versatile VST3 channel utility for swapping/muting channels, mid-side encoding, phase invert, and DC offset removal, distributed as a Linux VST3 archive."),
						genericArchivePackage("socalabs-expander", "SocaLabs", "Panner distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-stereo-enhancer", "SocaLabs", "Effect distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("socalabs-stereo-processor", "SocaLabs", "Effect distributed as Linux lv2, vst3, clap bundles."),
						genericArchivePackage("ildaeil", "Filipe Coelho (falkTX)", "Tool distributed as Linux vst3, vst, lv2, clap bundles."),
						genericArchivePackage("wolf-shaper", "Wolf Plugins", "Distortion distributed as Linux clap, lv2, vst3, vst bundles."),
						genericArchivePackage("showmidi", "Geert Bevin", "MIDI processor distributed as Linux clap, vst3, vst, lv2 bundles."),
						genericArchivePackage("maim", "Arden Butterfield", "Distortion distributed as Linux vst3 bundles."),
						genericArchivePackage("hammer-meissel", "Florian Mrugalla", "Filter distributed as Linux vst3 bundles."),
						genericArchivePackage("disflux", "Dimethoxy Audio", "Flanger effect distributed as a Linux archive (needs zstd or bsdtar to unpack the .tar.zst payload)."),
						genericArchivePackage("neuralnote", "Damien Ronssin", "MIDI processor distributed as Linux vst3 bundles."),
						genericArchivePackage("spectmorph", "Stefan Westerfeld", "Tool distributed as Linux clap, lv2, vst bundles."),
						genericArchivePackage("mucap", "Polygon", "MIDI processor distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("qpitch", "Skynse", "Pitch processor distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("glados", "Under The Mask", "Granular processor distributed as Linux vst3 bundles."),
						genericArchivePackage("sttr", "ManasWolrd", "Granular processor distributed as Linux vst3, lv2 bundles."),
						genericArchivePackage("uhhyou-plugins-juce", "ryukau", "Effect distributed as Linux vst3 bundles."),
						genericArchivePackage("sidstation-asid", "Dehli Musikk", "MIDI processor distributed as Linux vst3 bundles."),
						genericArchivePackage("tear", "FX-Mechanics", "MIDI processor distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("moto", "FX-Mechanics", "Tool distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("bloom", "FX-Mechanics", "Effect distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("flappy-chord", "FX-Mechanics", "MIDI processor distributed as Linux vst, vst3 bundles."),
						genericArchivePackage("plugdata", "Plugdata Team", "Tool distributed as Linux clap, vst3 bundles."),
						genericArchivePackage("calf-studio-gear", "Calf Studio Gear", "Effect available from the developer's website."),
						genericArchivePackage("bluelab", "BlueLab", "Effect available from the developer's website."),
						genericArchivePackage("unplugred", "UnplugRed", "Effect available from the developer's website."),
						genericArchivePackage("the-usual-suspects", "The Usual Suspects", "Effect available from the developer's website."),
						genericArchivePackage("stacker", "Ablaze", "Pitch processor available from the developer's website."),
						genericArchivePackage("lifter", "Ablaze", "Filter available from the developer's website."),
						genericArchivePackage("pitcher", "Ablaze", "Pitch processor available from the developer's website."),
						genericArchivePackage("acm-3sa-passive-filter", "ACMT", "Filter available from the developer's website."),
						genericArchivePackage("speedrum-lite", "Apisonic Audio", "Effect available from the developer's website."),
						genericArchivePackage("transperc", "Apisonic Audio", "Effect available from the developer's website."),
						genericArchivePackage("apu-loudness-contour", "APU Software", "Filter available from the developer's website."),
						genericArchivePackage("apu-truegain", "APU Software", "Effect available from the developer's website."),
						genericArchivePackage("formant-shaping", "ASAP", "Spectral processor available from the developer's website."),
						genericArchivePackage("spectral-clipping", "ASAP", "Clipper available from the developer's website."),
						genericArchivePackage("spectral-remix", "ASAP", "Spectral processor available from the developer's website."),
						genericArchivePackage("atkducker", "atkAudio", "Effect available from the developer's website."),
						genericArchivePackage("doubletake", "Audio Assault", "Effect available from the developer's website."),
						genericArchivePackage("breadslicer", "Audio Blast", "Effect available from the developer's website."),
						genericArchivePackage("filterjam", "AudioThing", "Filter available from the developer's website."),
						genericArchivePackage("big-mon", "Big Man Labs", "Tool available from the developer's website."),
						genericArchivePackage("melody-harmonizer", "Bitsonic", "MIDI processor available from the developer's website."),
						genericArchivePackage("plasticityfilter", "Bom Shanka Machines", "Filter available from the developer's website."),
						genericArchivePackage("youarenotcrazy", "Bruce James", "Tool available from the developer's website."),
						genericArchivePackage("anina", "CRQL", "Spectral processor available from the developer's website."),
						genericArchivePackage("transport", "DDMF", "Tool available from the developer's website."),
						genericArchivePackage("grn-lite", "FRCTL Audio", "Granular processor available from the developer's website."),
						genericArchivePackage("grn", "FRCTL Audio", "Granular processor available from the developer's website."),
						genericArchivePackage("tripledist", "FX-Mechanics", "Distortion available from the developer's website."),
						genericArchivePackage("piwheeg", "FX-Mechanics", "MIDI processor available from the developer's website."),
						genericArchivePackage("gband", "GVST", "Filter available from the developer's website."),
						genericArchivePackage("gclip", "GVST", "Clipper available from the developer's website."),
						genericArchivePackage("gfader", "GVST", "Effect available from the developer's website."),
						genericArchivePackage("ggain", "GVST", "Effect available from the developer's website."),
						genericArchivePackage("ggrain", "GVST", "Granular processor available from the developer's website."),
						genericArchivePackage("ghi", "GVST", "Filter available from the developer's website."),
						genericArchivePackage("glow", "GVST", "Filter available from the developer's website."),
						genericArchivePackage("glfo", "GVST", "Filter available from the developer's website."),
						genericArchivePackage("gnormal", "GVST", "Effect available from the developer's website."),
						genericArchivePackage("gsnap", "GVST", "Pitch processor available from the developer's website."),
						genericArchivePackage("stereoencoder", "IEM", "Effect available from the developer's website."),
						genericArchivePackage("allradecoder", "IEM", "Effect available from the developer's website."),
						genericArchivePackage("phlegetron", "igorski", "Distortion available from the developer's website."),
						genericArchivePackage("transformant", "igorski", "Filter available from the developer's website."),
						genericArchivePackage("pcm2612-retro-decimator-unit", "Inphonik", "Effect available from the developer's website."),
						genericArchivePackage("dense-fog-machine", "JoaCHIP", "Effect available from the developer's website."),
						genericArchivePackage("mars-distortion", "JoaCHIP", "Distortion available from the developer's website."),
						genericArchivePackage("mercury-filter", "JoaCHIP", "Filter available from the developer's website."),
						genericArchivePackage("kclip-zero", "Kazrog", "Clipper available from the developer's website."),
						genericArchivePackage("ab-reference", "MANNIX²", "Tool available from the developer's website."),
						genericArchivePackage("mix-space", "MANNIX²", "Spectral processor available from the developer's website."),
						genericArchivePackage("smear-campaign", "MANNIX²", "Filter available from the developer's website."),
						genericArchivePackage("detail-preserving-clipper", "MANNIX²", "Clipper available from the developer's website."),
						genericArchivePackage("mannix-phat", "MANNIX²", "Clipper available from the developer's website."),
						genericArchivePackage("iron-deck", "M Media Audio", "Tape processor available from the developer's website."),
						genericArchivePackage("harsmallow", "MousePlugins", "Spectral processor available from the developer's website."),
						genericArchivePackage("polarity-sc-dark", "Polarity", "Spectral processor available from the developer's website."),
						genericArchivePackage("polarity-res", "Polarity", "Effect available from the developer's website."),
						genericArchivePackage("polarity-recorder", "Polarity", "Tool available from the developer's website."),
						genericArchivePackage("skew", "Sinevibes", "Effect available from the developer's website."),
						genericArchivePackage("tarabia-mk1", "Smao Lab", "Distortion available from the developer's website."),
						genericArchivePackage("taratube", "Smao Lab", "Distortion available from the developer's website."),
						genericArchivePackage("taralead", "Smao Lab", "Distortion available from the developer's website."),
						genericArchivePackage("akira-filter", "Smao Lab", "Filter available from the developer's website."),
						genericArchivePackage("voclyrics", "Studio9 Plugins", "Tool available from the developer's website."),
						genericArchivePackage("lost-tapes", "SuperflyDSP", "Tape processor available from the developer's website."),
						genericArchivePackage("lost-vinyl", "SuperflyDSP", "Effect available from the developer's website."),
						genericArchivePackage("lost-sampler", "SuperflyDSP", "Effect available from the developer's website."),
						genericArchivePackage("stereo-automatic-flying-wahwah", "SuperflyDSP", "Effect available from the developer's website."),
						genericArchivePackage("tal-filter-2", "TAL Software", "Filter available from the developer's website."),
						genericArchivePackage("tal-vocoder", "TAL Software", "Effect available from the developer's website."),
						genericArchivePackage("tl-noisereducer", "ToneLib", "Effect available from the developer's website."),
						genericArchivePackage("uhbik-2-0", "u-he", "Effect available from the developer's website."),
						genericArchivePackage("bit-crusher", "Warmth", "Effect available from the developer's website."),
						genericArchivePackage("monstr", "White Elephant Audio", "Effect available from the developer's website."),
						genericArchivePackage("carve", "White Elephant Audio", "Distortion available from the developer's website."),
						genericArchivePackage("auto-tune", "x42", "Pitch processor available from the developer's website."),
						genericArchivePackage("whirl-speaker", "x42", "Effect available from the developer's website."),
						genericArchivePackage("groovetransfer", "Xeni Audio", "Effect available from the developer's website."),
						genericArchivePackage("tonespace", "mucoder", "Tool available from the developer's website."),
						genericArchivePackage("glitch2", "Illformed", "Effect available from the developer's website."),
					},
				},
			},
		},
		{
			ID:          "utilities",
			Name:        "Utilities",
			Description: "Audio-adjacent helpers and diagnostics.",
			Accent:      "#c084fc",
			Subcategories: []*Subcategory{
				{
					ID:          "creative-and-desktop",
					Name:        "Creative & Desktop",
					Description: "Standalone composition and utility apps that complement the plugin catalog.",
					Packages: []*Package{
						appImagePackage("ossia-score", "ossia", "Free, open-source intermedia sequencer for scripting interactive scenarios.", "ossia"),
						{
							ID:          "bambootracker",
							Name:        "BambooTracker",
							Vendor:      "BambooTracker",
							Summary:     "Music tracker for the Yamaha YM2608 sound chip.",
							Description: "Downloads the upstream BambooTracker ZIP into the current user's local Caracal app directory, then creates a user-local wrapper and desktop entry.",
							Notes: []string{
								"Does not require sudo.",
								"Runs from a user-local portable app directory so it works cleanly on immutable systems.",
							},
							Links: linkForID("bambootracker"),
							InstalledMarkers: []string{
								".local/share/caracal-software-installer/apps/bambootracker/current/bin/BambooTracker",
								".local/bin/bambootracker",
								".local/share/applications/bambootracker.desktop",
							},
							InstallActions: []Action{
								{Title: "Install BambooTracker", Exec: portableZipInstall("bambootracker", "BambooTracker", "bambootracker", "bambootracker", "Cross-platform music tracker for the Yamaha YM2608 sound chip")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall BambooTracker", Exec: portableZipUninstall("bambootracker", "bambootracker", "bambootracker")},
							},
						},
						appImagePackage("milkytracker", "MilkyTracker", "Music creation tool inspired by Fast Tracker 2.", "milky"),
						appImagePackage("musescore-studio", "MuseScore", "Standalone notation and scoring app distributed as a Linux AppImage.", "musescore"),
						genericArchivePackage("easylink", "PAA Audio", "Stream your DAW audio to any phone over WiFi in real-time with ultra-low latency."),
						alienDebPackage("unshuffle", "calloga", "Source-folder organizer that scans, classifies, and optionally builds a structured sample library on disk."),
						appImagePackage("stemkit", "danielravina", "GPU-accelerated stem splitter that runs locally with live progress and instrument-isolation presets, distributed as a Linux AppImage.", "stemkit"),
					},
				},
				{
					ID:          "system-tuning",
					Name:        "System Tuning",
					Description: "Checks and helpers for realtime audio setup.",
					Packages: []*Package{
						{
							ID:          "rtcqs",
							Name:        "RTCQS",
							Vendor:      "rtcqs",
							Summary:     "Realtime Configuration Quick Scan CLI and GUI.",
							Description: "Creates a user-local virtualenv under ~/.local/share/caracal-os/rtcqs, publishes wrapper commands in ~/.local/bin, and adds a desktop launcher for rtcqs_gui.",
							Notes: []string{
								"Does not require sudo.",
								"Installs into the current user's home directory.",
							},
							Links: linkForID("rtcqs"),
							InstalledMarkers: []string{
								".local/bin/rtcqs",
								".local/share/applications/rtcqs-gui.desktop",
							},
							InstallActions: []Action{
								{Title: "Install RTCQS", Exec: script("install-rtcqs.sh")},
							},
							UninstallActions: []Action{
								{Title: "Uninstall RTCQS", Exec: script("uninstall-rtcqs.sh")},
							},
						},
					},
				},
			},
		},
	}

	for _, category := range categories {
		for _, subcategory := range category.Subcategories {
			for _, pkg := range subcategory.Packages {
				entry := mustEntry(pkg.ID)
				pkg.SoftwareTypes = softwareTypesForPackage(pkg)
				pkg.OpenSource = boolFieldForID(pkg.ID, "open_source", false)
				pkg.HasFreeVersion = boolFieldForID(pkg.ID, "has_free_version", true)
				pkg.License = licenseForEntry(entry, pkg.OpenSource)
				pkg.Links = linksForEntry(entry)
				if !pkg.OpenSource {
					pkg.InstallActions = nil
					pkg.ExternalActionURL = strings.TrimSpace(entry["project_website"])
					if pkg.ExternalActionURL != "" {
						pkg.AvailabilityNote = "This proprietary package opens the developer website instead of downloading from Caracal."
					} else {
						pkg.AvailabilityNote = "This proprietary package is listed for reference only until a developer website is added."
					}
				}
			}
		}
	}

	return categories
}

func boolField(entry downloadindex.Entry, field string, defaultValue bool) bool {
	value := strings.TrimSpace(strings.ToLower(entry[field]))
	if value == "" {
		return defaultValue
	}
	switch value {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		return defaultValue
	}
}

func linksForEntry(entry downloadindex.Entry) []Link {
	openSource := boolField(entry, "open_source", false)
	var links []Link
	if entry["project_website"] != "" {
		links = append(links, Link{Label: "Site", URL: entry["project_website"]})
	}
	if openSource && entry["url"] != "" {
		links = append(links, Link{Label: "Download", URL: entry["url"]})
	}
	if openSource && entry["repo_url"] != "" {
		links = append(links, Link{Label: "Source", URL: entry["repo_url"]})
	}
	return links
}

func licenseForEntry(entry downloadindex.Entry, openSource bool) *License {
	if !openSource {
		return nil
	}

	label := normalizeLicenseLabel(entry["license_type"])
	if label == "" {
		return nil
	}

	return &License{
		Label: label,
		URL:   strings.TrimSpace(entry["link_to_license"]),
		Kind:  licenseKind(label),
	}
}

func normalizeLicenseLabel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "GPL", "GPL3", "GPL3.0", "GPL-3", "GPL-3.0":
		return "GPL-3.0"
	case "GPL2", "GPL-2", "GPL-2.0":
		return "GPL-2.0"
	case "AGPL", "AGPL3", "AGPL3.0", "AGPL-3", "AGPL-3.0":
		return "AGPL-3.0"
	case "LGPL", "LGPL3", "LGPL3.0", "LGPL-3", "LGPL-3.0":
		return "LGPL-3.0"
	case "APACHE", "APACHE2", "APACHE-2", "APACHE-2.0":
		return "Apache-2.0"
	case "MIT":
		return "MIT"
	case "BSD":
		return "BSD"
	case "VARIOUS":
		return "Various"
	default:
		return strings.TrimSpace(raw)
	}
}

func licenseKind(label string) string {
	kind := strings.ToLower(label)
	kind = strings.ReplaceAll(kind, ".", "-")
	kind = strings.ReplaceAll(kind, " ", "-")
	return kind
}

func CountPackages(categories []*Category) int {
	total := 0
	for _, category := range categories {
		for _, subcategory := range category.Subcategories {
			total += len(subcategory.Packages)
		}
	}
	return total
}

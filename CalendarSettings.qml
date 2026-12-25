import QtQuick
import Quickshell
import Quickshell.Io
import qs.Common
import qs.Widgets
import qs.Modules.Plugins
import qs.DCommon.Widgets

PluginSettings {
    id: root
    pluginId: "dankCalendar"

    StyledText {
        text: "CalDAV Account"
        font.pixelSize: Theme.fontSizeLarge
        font.weight: Font.Bold
        color: Theme.surfaceText
    }

    StringSetting {
        id: urlSetting
        settingKey: "caldavUrl"
        label: "CalDAV URL"
        description: "Base URL of your CalDAV server. All calendars under this account will be discovered automatically."
        placeholder: "https://caldav.icloud.com"
    }

    StringSetting {
        id: usernameSetting
        settingKey: "caldavUsername"
        label: "Username"
        placeholder: "user@example.com"
    }

    // Not a StringSetting: DMS would write the password to its settings file
    // in plain text. Connect hands it to the CLI, which stores it in the keyring.
    Column {
        id: account

        property bool failed: false
        property string status: ""

        function connect() {
            if (discover.running)
                return;
            // Versions before 0.7.0 kept the password here until the widget ran.
            if (root.loadValue("caldavPassword", ""))
                root.saveValue("caldavPassword", "");
            urlSetting.commit();
            usernameSetting.commit();
            if (!urlSetting.value || !usernameSetting.value || !passwordField.text) {
                failed = true;
                status = "Fill in the URL, username and password first.";
                return;
            }
            failed = false;
            status = "Connecting...";
            discover.output = "";
            discover.command = ["dankcalendar", "discover",
                "--url", urlSetting.value,
                "--username", usernameSetting.value,
                "--password-stdin",
                "--append"];
            discover.stdinEnabled = true;
            discover.running = true;
        }

        width: parent.width
        spacing: Theme.spacingS

        StyledText {
            text: "Password"
            font.pixelSize: Theme.fontSizeMedium
            font.weight: Font.Medium
            color: Theme.surfaceText
        }

        StyledText {
            width: parent.width
            text: "App-specific password for your CalDAV account. It is stored only in the system keyring."
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
            wrapMode: Text.WordWrap
        }

        DTextField {
            id: passwordField
            width: parent.width
            placeholderText: "Enter password..."
            echoMode: TextInput.Password
            onAccepted: account.connect()
        }

        DButton {
            text: "Connect"
            enabled: !discover.running
            onClicked: account.connect()
        }

        StyledText {
            width: parent.width
            text: account.status
            font.pixelSize: Theme.fontSizeSmall
            color: account.failed ? Theme.error : Theme.surfaceVariantText
            wrapMode: Text.WordWrap
            visible: text !== ""
        }

        Process {
            id: discover

            property string output: ""

            // exited does not come if the program could not be started. When it
            // does come, it has set the final status by the time this runs.
            onRunningChanged: {
                if (!running)
                    Qt.callLater(() => {
                        if (discover.running || account.status !== "Connecting...")
                            return;
                        account.failed = true;
                        account.status = "Could not start the dankcalendar helper. Check that it is installed.";
                    });
            }
            onStarted: {
                write(passwordField.text + "\n");
                // Closing stdin sends EOF so the CLI's stdin read completes.
                stdinEnabled = false;
            }
            stdout: SplitParser {
                onRead: data => discover.output += data
            }
            onExited: exitCode => {
                let result = {};
                try {
                    result = JSON.parse(discover.output);
                } catch (e) {}
                account.failed = exitCode !== 0 || result.success !== true;
                if (account.failed) {
                    account.status = result.error || "Could not connect to the account.";
                    return;
                }
                passwordField.text = "";
                // Tells a running widget to load the new calendars now.
                root.saveValue("accountConnectedAt", Date.now());
                account.status = "Connected. Calendars found: " + result.calendars.length + ".";
                if (result.older > 0)
                    account.status += " Older calendars with this username that were not found on this server: " + result.older
                        + ". They still use the password from before. If you no longer need them, remove them from the config file below.";
            }
        }
    }

    StyledText {
        width: parent.width
        readonly property string path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/dankcalendar/config.json"
        text: "Config file: <a href=\"file://" + path + "\">" + path + "</a>"
        textFormat: Text.StyledText
        font.pixelSize: Theme.fontSizeSmall
        color: Theme.surfaceVariantText
        wrapMode: Text.WordWrap
        linkColor: Theme.primary
        onLinkActivated: link => Qt.openUrlExternally(link)
    }

    StyledText {
        text: "Display"
        font.pixelSize: Theme.fontSizeLarge
        font.weight: Font.Bold
        color: Theme.surfaceText
    }

    SliderSetting {
        settingKey: "lookAheadDays"
        label: "Look-ahead (days)"
        description: "How many days into the future to show events"
        minimum: 1
        maximum: 30
        defaultValue: 14
    }

    SliderSetting {
        settingKey: "refreshInterval"
        label: "Refresh interval (minutes)"
        description: "How often to fetch events from the CalDAV server"
        minimum: 1
        maximum: 30
        defaultValue: 5
    }

    ToggleSetting {
        settingKey: "showLocation"
        label: "Show event location"
        description: "Display the location for events that have one"
        defaultValue: true
    }

    ToggleSetting {
        settingKey: "showDescription"
        label: "Show event details"
        description: "Display event details for events that have them"
        defaultValue: true
    }

    ToggleSetting {
        settingKey: "showCalendarName"
        label: "Show calendar name"
        description: "Display which calendar each event belongs to"
        defaultValue: true
    }

    ToggleSetting {
        settingKey: "hidePastEvents"
        label: "Hide past events"
        description: "Hide timed events after their start time has passed"
        defaultValue: false
    }

    ToggleSetting {
        settingKey: "showMeetLink"
        label: "Show Meet link"
        description: "Display a clickable Meet link for Google Calendar events"
        defaultValue: true
    }

    ToggleSetting {
        settingKey: "showRsvp"
        label: "Show RSVP count"
        description: "Display accepted/total attendee count for events"
        defaultValue: true
    }

    ToggleSetting {
        settingKey: "notificationsEnabled"
        label: "Desktop notifications"
        description: "Send a notification before upcoming events"
        defaultValue: true
    }

    SliderSetting {
        settingKey: "notifyMinutes"
        label: "Notify before (minutes)"
        description: "How many minutes before an event to send a notification"
        minimum: 1
        maximum: 60
        defaultValue: 15
    }
}

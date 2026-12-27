import QtQuick
import Quickshell
import Quickshell.Io
import qs.Common
import qs.Widgets
import qs.Modules.Plugins
import qs.DCommon.Widgets

PluginComponent {
    id: root
    pluginId: "dankCalendar"

    // The hour or the minute of a time. Every key press that makes a valid number
    // goes to the form at once, so the form always knows what the field shows. An
    // empty field stays empty, and the forms are not sent with one.
    component TimeField: TextInput {
        property int value: 0
        property int highest: 59
        property Item next: null
        signal edited(int typed)

        function showValue() {
            text = ("0" + value).slice(-2);
        }

        width: 28
        height: 20
        horizontalAlignment: TextInput.AlignHCenter
        verticalAlignment: TextInput.AlignVCenter
        font.pixelSize: Theme.fontSizeSmall
        font.family: "monospace"
        color: Theme.surfaceText
        maximumLength: 2
        inputMethodHints: Qt.ImhDigitsOnly
        selectByMouse: true
        // Only 0 to 9, as other digits would need to be converted.
        validator: RegularExpressionValidator {
            regularExpression: highest === 23 ? /[01]?[0-9]|2[0-3]/ : /[0-5]?[0-9]/
        }
        onTextEdited: {
            if (text === "") return;
            edited(Number(text));
            if (text.length === 2 && next) next.forceActiveFocus();
        }
        onValueChanged: if (text === "" || Number(text) !== value) showValue()
        onActiveFocusChanged: {
            if (activeFocus) selectAll();
            else if (text !== "") showValue();
        }
        onVisibleChanged: showValue()
        Component.onCompleted: showValue()
        Keys.onTabPressed: event => {
            event.accepted = true;
            if (next) next.forceActiveFocus();
        }
    }

    // ── Persisted settings ──────────────────────────────────────────
    property int lookAheadDays: 14
    property int refreshInterval: 5       // minutes
    property bool showLocation: true
    property bool showDescription: true
    property bool showCalendarName: true
    property bool hidePastEvents: false
    property bool showMeetLink: true
    property bool showRsvp: true
    property bool notificationsEnabled: true
    property int notifyMinutes: 15        // notify N minutes before event
    property real _accountConnectedAt: -1

    // ── Runtime state ───────────────────────────────────────────────
    property var events: []
    property int eventCount: 0
    property bool isLoading: true
    property bool hasError: false
    property string errorText: ""
    property string lastUpdated: ""
    property int currentMinuteTick: 0
    property var calendars: []            // [{index, name, url, readOnly}]
    property bool showAddForm: false
    property string addError: ""

    // New event form state
    // Chosen calendar in the add form. It stays when the calendar is removed, so
    // that the event does not go to another one unnoticed.
    property string addCalendarId: ""
    property string addTitle: ""
    // The day is kept at noon, and the times as minutes since midnight, exactly as
    // the form shows them. The helper refuses times that do not exist.
    property var addDay: noon(new Date())
    property int addStartTime: minutesOf(new Date())
    property int addEndTime: hourAfter(minutesOf(new Date()))
    property bool addEndsNextDay: false
    property bool addAllDay: false
    property string addLocation: ""
    property string addDescription: ""

    // Edit event form state
    property bool showEditForm: false
    property var editEvent: null        // the event object being edited
    property string editTitle: ""
    // Days are kept at noon and times as minutes since midnight, as in the add form.
    // For an all-day event, the end day is its last day.
    property var editStartDay: noon(new Date())
    property var editEndDay: noon(new Date())
    property int editStartTime: 0
    property int editEndTime: 0
    property bool editAllDay: false
    property string editOriginalDates: ""
    property string editError: ""
    property string editLocation: ""
    property string editDescription: ""

    // ── Internal ────────────────────────────────────────────────────
    property string _pendingOutput: ""
    property string _notifyOutput: ""
    property real _nextNotifyCheck: 0
    property real _notifyStarted: 0     // 0 if the running check is outdated
    property string _addOutput: ""
    property string _calOutput: ""
    property string _editOutput: ""
    property string _deleteOutput: ""

    // ── Load settings ───────────────────────────────────────────────
    function loadSettings() {
        if (!pluginService || !pluginService.loadPluginData) return;
        lookAheadDays = pluginService.loadPluginData(pluginId, "lookAheadDays", 14) || 14;
        refreshInterval = pluginService.loadPluginData(pluginId, "refreshInterval", 5) || 5;
        showLocation = pluginService.loadPluginData(pluginId, "showLocation", true) !== false;
        showDescription = pluginService.loadPluginData(pluginId, "showDescription", true) !== false;
        showCalendarName = pluginService.loadPluginData(pluginId, "showCalendarName", true) !== false;
        hidePastEvents = pluginService.loadPluginData(pluginId, "hidePastEvents", false) === true;
        showMeetLink = pluginService.loadPluginData(pluginId, "showMeetLink", true) !== false;
        showRsvp = pluginService.loadPluginData(pluginId, "showRsvp", true) !== false;
        notificationsEnabled = pluginService.loadPluginData(pluginId, "notificationsEnabled", true) !== false;
        notifyMinutes = pluginService.loadPluginData(pluginId, "notifyMinutes", 15) || 15;
        // Versions before 0.7.0 could leave the password here. Accounts are now
        // connected on the settings page, which never saves it.
        if (pluginService.loadPluginData(pluginId, "caldavPassword", ""))
            pluginService.savePluginData(pluginId, "caldavPassword", "");

        var connectedAt = pluginService.loadPluginData(pluginId, "accountConnectedAt", 0) || 0;
        if (_accountConnectedAt >= 0 && connectedAt !== _accountConnectedAt) {
            fetchEvents();
            fetchCalendars();
        }
        _accountConnectedAt = connectedAt;
    }

    Component.onCompleted: {
        loadSettings();
        fetchEvents();
        fetchCalendars();
    }

    Timer {
        interval: 3000
        running: true
        repeat: true
        onTriggered: root.loadSettings()
    }

    // ── Refresh timer ───────────────────────────────────────────────
    Timer {
        id: refreshTimer
        interval: root.refreshInterval * 60 * 1000
        running: true
        repeat: true
        onTriggered: root.fetchEvents()
    }

    // Reminders. The helper says when it has to look at the calendars again, which
    // is after a minute if an event is near, and else after five. The time is compared
    // every minute, as a long timer would stop while the computer sleeps.
    Timer {
        id: notifyTimer
        interval: 60000
        running: root.notificationsEnabled
        repeat: true
        // The second makes up for a timer that fires slightly early.
        onTriggered: if (Date.now() + 1000 >= root._nextNotifyCheck) root.checkNotifications()
    }

    Timer {
        id: minuteTimer
        interval: 60000
        running: true
        repeat: true
        onTriggered: root.currentMinuteTick++
    }

    // ── Fetch events ────────────────────────────────────────────────
    function fetchEvents() {
        // New events can need an earlier reminder.
        checkNotificationsSoon();
        _pendingOutput = "";
        fetchProc.command = ["dankcalendar", "list", "--days", "" + root.lookAheadDays];
        fetchProc.running = true;
    }

    Process {
        id: fetchProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._pendingOutput += data + "\n"; }
        }
        onExited: (exitCode, exitStatus) => {
            try {
                var json = JSON.parse(root._pendingOutput.trim());
                if (json.error) {
                    root.hasError = true;
                    root.errorText = json.error;
                } else {
                    root.events = json.events || [];
                    root.eventCount = json.count || 0;
                    root.hasError = false;
                }
            } catch (e) {
                root.hasError = true;
                root.errorText = root._pendingOutput.trim()
                    ? "Parse error"
                    : "Configure your CalDAV account in plugin settings";
            }
            root.isLoading = false;

            var now = new Date();
            root.lastUpdated = ("0" + now.getHours()).slice(-2) + ":" + ("0" + now.getMinutes()).slice(-2);
        }
    }

    // ── Fetch calendars (for add form) ──────────────────────────────
    function fetchCalendars() {
        _calOutput = "";
        calProc.command = ["dankcalendar", "calendars"];
        calProc.running = true;
    }

    Process {
        id: calProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._calOutput += data + "\n"; }
        }
        onExited: {
            try {
                var json = JSON.parse(root._calOutput.trim());
                root.calendars = json.calendars || [];
                if (root.addCalendarId === "") {
                    var writable = root.calendars.filter(c => c.readOnly !== true);
                    var first = writable.length > 0 ? writable[0] : root.calendars[0];
                    root.addCalendarId = first ? first.id : "";
                }
            } catch (e) {
                root.calendars = [];
            }
        }
    }

    // ── Check notifications ─────────────────────────────────────────
    onNotifyMinutesChanged: checkNotificationsSoon()

    function checkNotificationsSoon() {
        _nextNotifyCheck = 0;
        _notifyStarted = 0;
    }

    function checkNotifications() {
        if (notifyProc.running) return;
        _notifyStarted = Date.now();
        _notifyOutput = "";
        notifyProc.command = ["dankcalendar", "notify", "--before", "" + root.notifyMinutes];
        notifyProc.running = true;
    }

    Process {
        id: notifyProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._notifyOutput += data + "\n"; }
        }
        onExited: {
            try {
                const next = JSON.parse(root._notifyOutput.trim()).nextCheck;
                // Counts from the start, as the helper does.
                if (next > 0 && root._notifyStarted > 0)
                    root._nextNotifyCheck = root._notifyStarted + next * 1000;
            } catch (e) {
                // Looks again in a minute.
            }
        }
    }

    // ── Helpers ─────────────────────────────────────────────────────
    function pad2(n) { return ("0" + n).slice(-2); }

    // Returns "YYYY-MM-DD" — used by add for all-day events
    function formatISODate(d) {
        return d.getFullYear() + "-" + pad2(d.getMonth() + 1) + "-" + pad2(d.getDate());
    }

    // Returns "YYYYMMDD" — used by edit --start-date / --end-date
    function formatQcalDate(d) {
        return "" + d.getFullYear() + pad2(d.getMonth() + 1) + pad2(d.getDate());
    }

    // Returns "HHMM" — used by edit --start-time / --end-time
    function formatQcalTime(minutes) {
        return pad2(Math.floor(minutes / 60)) + pad2(minutes % 60);
    }

    // The forms calculate only with days and clock times, never with moments, so
    // that a clock change cannot alter what the user entered. Days are kept at
    // noon, because in some time zones the clock skips midnight on some days.
    function noon(d) {
        return new Date(d.getFullYear(), d.getMonth(), d.getDate(), 12);
    }

    function dayAfter(day, days) {
        return new Date(day.getFullYear(), day.getMonth(), day.getDate() + days, 12);
    }

    // Reads the day of "YYYY-MM-DD" or "YYYY-MM-DDTHH:MM:SS".
    function dayOf(text) {
        var parts = text.split("T")[0].split("-");
        return new Date(parseInt(parts[0]), parseInt(parts[1]) - 1, parseInt(parts[2]), 12);
    }

    // Says on which day the edited event ends, if that is not the day it starts.
    // The time fields do not show it.
    function editEndDayText() {
        var end = editAllDay ? editLastDay() : editEndDay;
        if (end.toDateString() === editStartDay.toDateString()) return "";
        return "Ends on " + end.toLocaleDateString(Qt.locale(), "dddd d MMMM yyyy");
    }

    // ── Add event ───────────────────────────────────────────────────
    function minutesOf(d) {
        return d.getHours() * 60 + d.getMinutes();
    }

    // The default end. It stays on the same day.
    function hourAfter(minutes) {
        return Math.min(minutes + 60, 1439);
    }

    // Moves a time of the add form and stays on the same day.
    function stepTime(minutes, by) {
        return (minutes + by + 1440) % 1440;
    }

    function addTimeArg(day, minutes) {
        return formatISODate(day) + "T" + pad2(Math.floor(minutes / 60)) + ":" + pad2(minutes % 60);
    }

    function addEvent() {
        if (!addTitle) return;
        // Only add to a calendar that the form shows as selected.
        if (!calendars.some(c => c.id === addCalendarId)) {
            addError = "Your calendars are being loaded again. Check the selected calendar, then add the event.";
            fetchCalendars();
            return;
        }

        _addOutput = "";
        var cmd = ["dankcalendar", "add",
            "--calendar-id", addCalendarId,
            "--summary", addTitle];

        if (addAllDay) {
            cmd = cmd.concat(["--start", formatISODate(addDay), "--all-day"]);
        } else {
            var endDay = dayAfter(addDay, addEndsNextDay ? 1 : 0);
            cmd = cmd.concat(["--start", addTimeArg(addDay, addStartTime), "--end", addTimeArg(endDay, addEndTime)]);
        }

        if (addLocation) { cmd.push("--location"); cmd.push(addLocation); }
        if (addDescription) { cmd.push("--description"); cmd.push(addDescription); }
        addProc.command = cmd;
        addProc.running = true;
    }

    Process {
        id: addProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._addOutput += data + "\n"; }
        }
        onExited: (exitCode, exitStatus) => {
            try {
                var json = JSON.parse(root._addOutput.trim());
                if (json.success) {
                    root.addTitle = "";
                    root.addLocation = "";
                    root.addDescription = "";
                    root.addDay = root.noon(new Date());
                    root.addStartTime = root.minutesOf(new Date());
                    root.addEndTime = root.hourAfter(root.addStartTime);
                    root.addEndsNextDay = false;
                    root.addError = "";
                    root.showAddForm = false;
                    root.fetchEvents();
                } else {
                    root.addError = json.error || "Failed to add event";
                }
            } catch (e) {
                root.addError = "Failed to add event";
            }
        }
    }

    // ── Edit event ────────────────────────────────────────────────────
    function openEditForm(ev) {
        editEvent = ev;
        editTitle = ev.title;
        editAllDay = ev.allDay;
        editLocation = ev.location || "";
        editDescription = ev.description || "";
        editError = "";

        editStartDay = dayOf(ev.start);
        editEndDay = dayOf(ev.end);
        if (ev.allDay) {
            // The end day of an all-day event is not part of the event.
            editEndDay = dayAfter(editEndDay, -1);
            if (editEndDay < editStartDay) editEndDay = editStartDay;
            // For when the event gets times.
            editStartTime = 12 * 60;
            editEndTime = 13 * 60;
        } else {
            editStartTime = timeOf(ev.start);
            editEndTime = timeOf(ev.end);
        }

        editOriginalDates = editDateArgs().join(" ");
        showEditForm = true;
        showAddForm = false;
    }

    // Reads the time of "YYYY-MM-DDTHH:MM:SS" in minutes since midnight.
    function timeOf(text) {
        var parts = /T(\d\d):(\d\d)/.exec(text);
        return parts ? parseInt(parts[1]) * 60 + parseInt(parts[2]) : 0;
    }

    // Moves the edited event to another day. It keeps its times and number of days.
    function moveEditStart(year, month, day) {
        var start = new Date(year, month, day, 12);
        editEndDay = dayAfter(editEndDay, Math.round((start - editStartDay) / 86400000));
        editStartDay = start;
    }

    // Moves the end, also past midnight.
    function stepEditEnd(by) {
        var time = editEndTime + by;
        if (time < 0 || time >= 1440) editEndDay = dayAfter(editEndDay, time < 0 ? -1 : 1);
        editEndTime = stepTime(editEndTime, by);
    }

    // The last day of the edited event if it is saved as an all-day event. An end
    // at midnight belongs to the day before.
    function editLastDay() {
        return editEndTime === 0 && editEndDay > editStartDay ? dayAfter(editEndDay, -1) : editEndDay;
    }

    function editDateArgs() {
        if (!editAllDay) {
            return ["--start-date", formatQcalDate(editStartDay), "--start-time", formatQcalTime(editStartTime),
                "--end-date", formatQcalDate(editEndDay), "--end-time", formatQcalTime(editEndTime)];
        }
        // The end day of an all-day event is not part of the event.
        return ["--all-day", "--start-date", formatQcalDate(editStartDay), "--end-date", formatQcalDate(dayAfter(editLastDay(), 1))];
    }

    // Sends only what was changed in the form, because the event may contain more
    // than the form shows. The ETag makes the server refuse a change to an event
    // that is newer than the form.
    function saveEdit() {
        if (!editEvent || !editEvent.filename) return;

        var changes = [];
        if (editTitle !== editEvent.title) changes.push("--title", editTitle);
        if (editLocation !== (editEvent.location || "")) changes.push("--location", editLocation);
        if (editDescription !== (editEvent.description || "")) changes.push("--description", editDescription);
        var dates = editDateArgs();
        if (dates.join(" ") !== editOriginalDates) changes = changes.concat(dates);
        if (changes.length === 0) {
            showEditForm = false;
            editEvent = null;
            return;
        }

        _editOutput = "";
        editProc.command = ["dankcalendar", "edit",
            "--calendar-id", editEvent.calendarId,
            "--filename", editEvent.filename, "--etag", editEvent.etag || ""].concat(changes);
        editProc.running = true;
    }

    function deleteEvent() {
        if (!editEvent || !editEvent.filename) return;
        _deleteOutput = "";
        deleteProc.command = ["dankcalendar", "delete",
            "--calendar-id", editEvent.calendarId,
            "--filename", editEvent.filename, "--etag", editEvent.etag || ""];
        deleteProc.running = true;
    }

    Process {
        id: editProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._editOutput += data + "\n"; }
        }
        onExited: (exitCode, exitStatus) => {
            try {
                var json = JSON.parse(root._editOutput.trim());
                if (json.success) {
                    root.showEditForm = false;
                    root.editEvent = null;
                    root.editError = "";
                    root.fetchEvents();
                } else {
                    root.editError = json.error || "Failed to save changes";
                    root.fetchEvents();
                }
            } catch (e) {
                root.editError = "Failed to save changes";
            }
        }
    }

    Process {
        id: deleteProc
        running: false
        stdout: SplitParser {
            onRead: data => { root._deleteOutput += data + "\n"; }
        }
        onExited: (exitCode, exitStatus) => {
            try {
                var json = JSON.parse(root._deleteOutput.trim());
                if (json.success) {
                    root.showEditForm = false;
                    root.editEvent = null;
                    root.editError = "";
                    root.fetchEvents();
                } else {
                    root.editError = json.error || "Failed to delete event";
                    root.fetchEvents();
                }
            } catch (e) {
                root.editError = "Failed to delete event";
            }
        }
    }

    // ── Display helpers ─────────────────────────────────────────────
    function nextEventSummary() {
        if (isLoading) return "Cal ...";
        if (hasError) return "Cal \u2013";
        var visible = visibleEvents();
        if (visible.length === 0) return "No events";
        var ev = visible[0];
        var timeStr = formatEventTime(ev);
        var dayPrefix = eventDayPrefix(ev);
        var calName = calendarName(ev);
        var maxTitle = 20;
        var title = ev.title.length > maxTitle ? ev.title.substring(0, maxTitle - 2) + "\u2026" : ev.title;
        var summary = dayPrefix + timeStr + " " + title;
        if (calName) summary += " \u00b7 " + calName;
        return summary;
    }

    function eventDayPrefix(ev) {
        var d = dayOf(ev.start);
        var now = new Date();
        var tomorrow = new Date(now);
        tomorrow.setDate(tomorrow.getDate() + 1);

        var dDay = d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate();
        var nDay = now.getFullYear() * 10000 + (now.getMonth() + 1) * 100 + now.getDate();
        var tDay = tomorrow.getFullYear() * 10000 + (tomorrow.getMonth() + 1) * 100 + tomorrow.getDate();

        if (dDay === nDay) return "";
        if (dDay === tDay) return "Tmw ";
        var days = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
        return days[d.getDay()] + " ";
    }

    function formatEventTime(ev) {
        if (ev.allDay) return "All day";
        if (ev.start.indexOf("T") === -1) return "All day";
        var parts = ev.start.split("T");
        if (parts.length < 2) return "";
        return parts[1].substring(0, 5);
    }

    function formatEventEndTime(ev) {
        if (ev.allDay) return "";
        if (ev.end.indexOf("T") === -1) return "";
        var parts = ev.end.split("T");
        if (parts.length < 2) return "";
        return parts[1].substring(0, 5);
    }

    function formatDateHeader(dateStr) {
        var d = dayOf(dateStr);
        var now = new Date();
        var tomorrow = new Date(now);
        tomorrow.setDate(tomorrow.getDate() + 1);

        var dDay = d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate();
        var nDay = now.getFullYear() * 10000 + (now.getMonth() + 1) * 100 + now.getDate();
        var tDay = tomorrow.getFullYear() * 10000 + (tomorrow.getMonth() + 1) * 100 + tomorrow.getDate();

        var days = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
        var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

        if (dDay === nDay) return "Today";
        if (dDay === tDay) return "Tomorrow";
        return days[d.getDay()] + ", " + months[d.getMonth()] + " " + d.getDate();
    }

    function eventDateKey(ev) {
        return ev.start.split("T")[0];
    }

    function parseEventStart(ev) {
        if (!ev || ev.allDay || !ev.start || ev.start.indexOf("T") === -1) return null;
        var parts = ev.start.split("T");
        var d = parts[0].split("-");
        var t = parts[1].split(":");
        if (d.length < 3 || t.length < 2) return null;
        return new Date(parseInt(d[0]), parseInt(d[1]) - 1, parseInt(d[2]), parseInt(t[0]), parseInt(t[1]), 0, 0);
    }

    function isPastEvent(ev) {
        currentMinuteTick;
        if (!hidePastEvents) return false;
        var start = parseEventStart(ev);
        if (start === null) return false;
        return start.getTime() <= new Date().getTime();
    }

    function visibleEvents() {
        currentMinuteTick;
        if (!hidePastEvents) return events;
        var filtered = [];
        for (var i = 0; i < events.length; i++) {
            if (!isPastEvent(events[i])) filtered.push(events[i]);
        }
        return filtered;
    }

    function groupedEvents() {
        var groups = [];
        var currentDate = "";
        var currentGroup = null;
        var visible = visibleEvents();
        for (var i = 0; i < visible.length; i++) {
            var dk = eventDateKey(visible[i]);
            if (dk !== currentDate) {
                currentDate = dk;
                currentGroup = { date: visible[i].start, events: [] };
                groups.push(currentGroup);
            }
            currentGroup.events.push(visible[i]);
        }
        return groups;
    }

    function pillCountText() {
        if (isLoading) return "...";
        if (hasError) return "\u2013";
        return "" + visibleEvents().length;
    }

    function calendarName(ev) {
        for (var i = 0; i < calendars.length; i++) {
            if (calendars[i].id === ev.calendarId) return calendars[i].name;
        }
        return "Calendar " + ev.calendarIndex;
    }

    // ── Horizontal bar pill ─────────────────────────────────────────
    horizontalBarPill: Component {
        Row {
            spacing: Theme.spacingS
            anchors.verticalCenter: parent.verticalCenter

            StyledText {
                text: root.nextEventSummary()
                font.pixelSize: Theme.fontSizeMedium
                color: Theme.surfaceText
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                maximumLineCount: 1
            }
        }
    }

    // ── Vertical bar pill ───────────────────────────────────────────
    verticalBarPill: Component {
        Column {
            spacing: 1
            anchors.horizontalCenter: parent.horizontalCenter

            StyledText {
                text: root.pillCountText()
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceText
                anchors.horizontalCenter: parent.horizontalCenter
            }

            StyledText {
                text: "cal"
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
                anchors.horizontalCenter: parent.horizontalCenter
            }
        }
    }

    // ── Popout panel ────────────────────────────────────────────────
    popoutContent: Component {
        Item {
            implicitWidth: root.popoutWidth
            implicitHeight: root.popoutHeight

        Flickable {
            anchors.fill: parent
            contentWidth: parent.width
            contentHeight: contentColumn.height
            clip: true
            flickableDirection: Flickable.VerticalFlick
            boundsBehavior: Flickable.StopAtBounds

        Column {
            id: contentColumn
            width: parent.width
            spacing: Theme.spacingL
            Component.onCompleted: { root.showAddForm = false; root.showEditForm = false; }

            // ── Header ──────────────────────────────────────────────
            Row {
                width: parent.width

                Column {
                    spacing: Theme.spacingXS

                    StyledText {
                        text: "Calendar"
                        font.pixelSize: Theme.fontSizeXLarge
                        font.weight: Font.Bold
                        color: Theme.surfaceText
                    }

                    StyledText {
                        text: root.lastUpdated ? ("Updated " + root.lastUpdated) : ""
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                        visible: root.lastUpdated !== ""
                    }
                }

                Item { width: Theme.spacingM; height: 1 }

                // Refresh button
                Rectangle {
                    width: 28; height: 28
                    radius: Theme.cornerRadius
                    color: mouseRefresh.containsMouse ? Theme.withAlpha(Theme.primary, 0.2) : "transparent"
                    anchors.verticalCenter: parent.verticalCenter

                    DIcon { anchors.centerIn: parent; name: "refresh"; size: 16; color: Theme.primary }

                    MouseArea {
                        id: mouseRefresh; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                        onClicked: { root.isLoading = true; root.fetchEvents(); root.fetchCalendars(); }
                    }
                }

                // Add event button
                Rectangle {
                    width: 28; height: 28
                    radius: Theme.cornerRadius
                    color: mouseAdd.containsMouse ? Theme.withAlpha(Theme.primary, 0.2) : "transparent"
                    anchors.verticalCenter: parent.verticalCenter

                    StyledText {
                        text: "+"; font.pixelSize: Theme.fontSizeLarge; font.weight: Font.Bold
                        color: Theme.primary; anchors.centerIn: parent
                    }

                    MouseArea {
                        id: mouseAdd; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                        onClicked: { root.showAddForm = !root.showAddForm; root.showEditForm = false; }
                    }
                }
            }

            // ── Error / loading / empty states ──────────────────────
            StyledText {
                text: root.errorText
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
                visible: root.hasError
                width: parent.width
                wrapMode: Text.WordWrap
            }

            StyledText {
                text: "Loading events..."
                font.pixelSize: Theme.fontSizeMedium
                color: Theme.surfaceVariantText
                visible: root.isLoading
            }

            StyledText {
                text: "No upcoming events in the next " + root.lookAheadDays + " days."
                color: Theme.surfaceVariantText
                font.pixelSize: Theme.fontSizeMedium
                visible: !root.isLoading && !root.hasError && root.visibleEvents().length === 0 && !root.showAddForm
            }

            // ── Add event form ──────────────────────────────────────
            Column {
                width: parent.width
                spacing: Theme.spacingS
                visible: root.showAddForm

                Row {
                    spacing: Theme.spacingS
                    width: parent.width

                    Rectangle {
                        width: 28; height: 28
                        radius: Theme.cornerRadius
                        color: addBackArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"
                        DIcon { anchors.centerIn: parent; name: "arrow_back"; size: 14; color: Theme.primary }
                        MouseArea {
                            id: addBackArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                            onClicked: root.showAddForm = false
                        }
                    }

                    StyledText {
                        text: "New Event"
                        font.pixelSize: Theme.fontSizeMedium
                        font.weight: Font.Bold
                        color: Theme.surfaceText
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }

                // Calendar selector
                Column {
                    width: parent.width
                    spacing: Theme.spacingXS
                    visible: root.calendars.length > 0

                    StyledText {
                        text: "Calendar:"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                    }

                    Flow {
                        width: parent.width
                        spacing: Theme.spacingS

                        Repeater {
                            model: root.calendars

                            Rectangle {
                                property bool isReadOnly: modelData.readOnly === true
                                // Also for a read-only one, so the form always shows where the event goes.
                                property bool isSelected: root.addCalendarId === modelData.id

                                width: calBtnRow.width + Theme.spacingM * 2
                                height: 30
                                radius: Theme.cornerRadius
                                color: isSelected
                                    ? Theme.withAlpha(Theme.primary, 0.25)
                                    : Theme.surfaceContainerHigh
                                border.width: isSelected ? 1 : 0
                                border.color: Theme.primary
                                opacity: isReadOnly ? 0.5 : 1.0

                                Row {
                                    id: calBtnRow
                                    anchors.centerIn: parent
                                    spacing: Theme.spacingXS

                                    DIcon {
                                        name: "lock"
                                        size: 12
                                        color: Theme.surfaceVariantText
                                        visible: isReadOnly
                                        anchors.verticalCenter: parent.verticalCenter
                                    }

                                    StyledText {
                                        text: modelData.name || ("Calendar " + modelData.index)
                                        font.pixelSize: Theme.fontSizeSmall
                                        font.weight: isSelected ? Font.Medium : Font.Normal
                                        color: isSelected ? Theme.primary : Theme.surfaceText
                                        anchors.verticalCenter: parent.verticalCenter
                                    }
                                }

                                MouseArea {
                                    anchors.fill: parent
                                    cursorShape: isReadOnly ? Qt.ArrowCursor : Qt.PointingHandCursor
                                    onClicked: {
                                        if (!isReadOnly) {
                                            root.addCalendarId = modelData.id;
                                            root.addError = "";
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // Title
                TextInput {
                    width: parent.width
                    height: 32
                    text: root.addTitle
                    color: Theme.surfaceText
                    font.pixelSize: Theme.fontSizeMedium
                    clip: true
                    onTextChanged: root.addTitle = text

                    Rectangle {
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        radius: Theme.cornerRadius
                        z: -1
                    }

                    Text {
                        text: "Event title"
                        color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        font.pixelSize: Theme.fontSizeMedium
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: parent.left
                        anchors.leftMargin: Theme.spacingS
                        visible: root.addTitle === ""
                    }

                    leftPadding: Theme.spacingS
                    verticalAlignment: TextInput.AlignVCenter
                }

                // Location
                TextInput {
                    width: parent.width
                    height: 32
                    text: root.addLocation
                    color: Theme.surfaceText
                    font.pixelSize: Theme.fontSizeMedium
                    clip: true
                    onTextChanged: root.addLocation = text

                    Rectangle {
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        radius: Theme.cornerRadius
                        z: -1
                    }

                    Text {
                        text: "Location (optional)"
                        color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        font.pixelSize: Theme.fontSizeMedium
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: parent.left
                        anchors.leftMargin: Theme.spacingS
                        visible: root.addLocation === ""
                    }

                    leftPadding: Theme.spacingS
                    verticalAlignment: TextInput.AlignVCenter
                }

                Column {
                    width: parent.width
                    spacing: Theme.spacingXS

                    StyledText {
                        text: "Details"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                    }

                    TextEdit {
                        width: parent.width
                        height: Math.max(96, contentHeight + Theme.spacingM)
                        text: root.addDescription
                        color: Theme.surfaceText
                        font.pixelSize: Theme.fontSizeMedium
                        wrapMode: TextEdit.Wrap
                        selectByMouse: true
                        onTextChanged: root.addDescription = text

                        Rectangle {
                            anchors.fill: parent
                            color: "transparent"
                            border.width: 1
                            border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                            radius: Theme.cornerRadius
                            z: -1
                        }

                        Text {
                            text: "Optional event details"
                            color: Theme.withAlpha(Theme.surfaceText, 0.3)
                            font.pixelSize: Theme.fontSizeMedium
                            anchors.top: parent.top
                            anchors.topMargin: Theme.spacingS
                            anchors.left: parent.left
                            anchors.leftMargin: Theme.spacingS
                            visible: root.addDescription === ""
                        }

                        leftPadding: Theme.spacingS
                        rightPadding: Theme.spacingS
                        topPadding: Theme.spacingS
                        bottomPadding: Theme.spacingS
                    }
                }

                // ── Calendar grid date picker ──────────────────────
                Column {
                    width: parent.width
                    spacing: Theme.spacingXS

                    // Month/year navigation header
                    Row {
                        width: parent.width
                        height: 28

                        Rectangle {
                            width: 28; height: 28
                            radius: Theme.cornerRadius
                            color: prevMonthArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"

                            DIcon {
                                anchors.centerIn: parent
                                name: "chevron_left"
                                size: 14
                                color: Theme.primary
                            }

                            MouseArea {
                                id: prevMonthArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    root.addDay = new Date(root.addDay.getFullYear(), root.addDay.getMonth() - 1, root.addDay.getDate(), 12);
                                }
                            }
                        }

                        StyledText {
                            width: parent.width - 56
                            height: 28
                            text: root.addDay.toLocaleDateString(Qt.locale(), "MMMM yyyy")
                            font.pixelSize: Theme.fontSizeMedium
                            font.weight: Font.Medium
                            color: Theme.surfaceText
                            horizontalAlignment: Text.AlignHCenter
                            verticalAlignment: Text.AlignVCenter
                        }

                        Rectangle {
                            width: 28; height: 28
                            radius: Theme.cornerRadius
                            color: nextMonthArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"

                            DIcon {
                                anchors.centerIn: parent
                                name: "chevron_right"
                                size: 14
                                color: Theme.primary
                            }

                            MouseArea {
                                id: nextMonthArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    root.addDay = new Date(root.addDay.getFullYear(), root.addDay.getMonth() + 1, root.addDay.getDate(), 12);
                                }
                            }
                        }
                    }

                    // Day-of-week headers
                    Row {
                        width: parent.width
                        height: 18

                        Repeater {
                            model: {
                                var days = [];
                                var loc = Qt.locale();
                                var qtFirst = loc.firstDayOfWeek;
                                for (var i = 0; i < 7; ++i) {
                                    var qtDay = ((qtFirst - 1 + i) % 7) + 1;
                                    days.push(loc.dayName(qtDay, Locale.ShortFormat));
                                }
                                return days;
                            }

                            Rectangle {
                                width: parent.width / 7
                                height: 18
                                color: "transparent"

                                StyledText {
                                    anchors.centerIn: parent
                                    text: modelData
                                    font.pixelSize: 10
                                    color: Theme.withAlpha(Theme.surfaceText, 0.6)
                                    font.weight: Font.Medium
                                }
                            }
                        }
                    }

                    // 6x7 calendar grid
                    Grid {
                        id: datePickerGrid
                        width: parent.width
                        columns: 7
                        rows: 6

                        property int displayMonth: root.addDay.getMonth()
                        property int displayYear: root.addDay.getFullYear()

                        property date firstDay: {
                            var firstOfMonth = new Date(displayYear, displayMonth, 1, 12);
                            var loc = Qt.locale();
                            var jsFirst = (loc.firstDayOfWeek) % 7;
                            var dow = firstOfMonth.getDay();
                            var diff = (dow - jsFirst + 7) % 7;
                            var d = new Date(firstOfMonth);
                            d.setDate(d.getDate() - diff);
                            return d;
                        }

                        Repeater {
                            model: 42

                            Rectangle {
                                property date dayDate: {
                                    var d = new Date(datePickerGrid.firstDay);
                                    d.setDate(d.getDate() + index);
                                    return d;
                                }
                                property bool isCurrentMonth: dayDate.getMonth() === datePickerGrid.displayMonth
                                property bool isToday: dayDate.toDateString() === new Date().toDateString()
                                property bool isSelected: dayDate.toDateString() === root.addDay.toDateString()

                                width: datePickerGrid.width / 7
                                height: 28
                                color: "transparent"

                                Rectangle {
                                    anchors.centerIn: parent
                                    width: 24; height: 24
                                    radius: 12
                                    color: isSelected ? Theme.primary
                                         : isToday ? Theme.withAlpha(Theme.primary, 0.12)
                                         : dayClickArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.08)
                                         : "transparent"

                                    StyledText {
                                        anchors.centerIn: parent
                                        text: dayDate.getDate()
                                        font.pixelSize: 11
                                        color: isSelected ? Theme.primaryText
                                             : isToday ? Theme.primary
                                             : isCurrentMonth ? Theme.surfaceText
                                             : Theme.withAlpha(Theme.surfaceText, 0.35)
                                        font.weight: (isToday || isSelected) ? Font.Medium : Font.Normal
                                    }
                                }

                                MouseArea {
                                    id: dayClickArea
                                    anchors.fill: parent
                                    hoverEnabled: true
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: root.addDay = root.noon(dayDate)
                                }
                            }
                        }
                    }

                    // All-day toggle
                    Row {
                        spacing: Theme.spacingS
                        anchors.horizontalCenter: parent.horizontalCenter

                        Rectangle {
                            width: alldayLabel.width + Theme.spacingM * 2
                            height: 28
                            radius: Theme.cornerRadius
                            color: root.addAllDay
                                ? Theme.withAlpha(Theme.primary, 0.2)
                                : Theme.surfaceContainerHigh

                            StyledText {
                                id: alldayLabel
                                text: "All day"
                                font.pixelSize: Theme.fontSizeSmall
                                color: root.addAllDay ? Theme.primary : Theme.surfaceVariantText
                                anchors.centerIn: parent
                            }

                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.addAllDay = !root.addAllDay
                            }
                        }

                        Rectangle {
                            width: nextDayLabel.width + Theme.spacingM * 2
                            height: 28
                            radius: Theme.cornerRadius
                            visible: !root.addAllDay
                            color: root.addEndsNextDay
                                ? Theme.withAlpha(Theme.primary, 0.2)
                                : Theme.surfaceContainerHigh

                            StyledText {
                                id: nextDayLabel
                                text: "Ends next day"
                                font.pixelSize: Theme.fontSizeSmall
                                color: root.addEndsNextDay ? Theme.primary : Theme.surfaceVariantText
                                anchors.centerIn: parent
                            }

                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.addEndsNextDay = !root.addEndsNextDay
                            }
                        }
                    }
                }

                // Start/End time picker with editable fields
                Row {
                    spacing: Theme.spacingXS
                    anchors.horizontalCenter: parent.horizontalCenter
                    visible: !root.addAllDay

                    StyledText {
                        text: "Start"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    // Start hour
                    Column {
                        spacing: 2
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addStartTime = root.stepTime(root.addStartTime, 60)
                        }
                        TimeField {
                            id: startHourInput
                            value: Math.floor(root.addStartTime / 60)
                            highest: 23
                            next: startMinInput
                            onEdited: typed => root.addStartTime = typed * 60 + root.addStartTime % 60
                        }
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addStartTime = root.stepTime(root.addStartTime, -60)
                        }
                    }

                    StyledText {
                        text: ":"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceText
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    // Start minute
                    Column {
                        spacing: 2
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addStartTime = root.stepTime(root.addStartTime, 5)
                        }
                        TimeField {
                            id: startMinInput
                            value: root.addStartTime % 60
                            highest: 59
                            next: endHourInput
                            onEdited: typed => root.addStartTime += typed - root.addStartTime % 60
                        }
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addStartTime = root.stepTime(root.addStartTime, -5)
                        }
                    }

                    Item { width: Theme.spacingS; height: 1 }

                    StyledText {
                        text: "End"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    // End hour
                    Column {
                        spacing: 2
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addEndTime = root.stepTime(root.addEndTime, 60)
                        }
                        TimeField {
                            id: endHourInput
                            value: Math.floor(root.addEndTime / 60)
                            highest: 23
                            next: endMinInput
                            onEdited: typed => root.addEndTime = typed * 60 + root.addEndTime % 60
                        }
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addEndTime = root.stepTime(root.addEndTime, -60)
                        }
                    }

                    StyledText {
                        text: ":"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceText
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    // End minute
                    Column {
                        spacing: 2
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addEndTime = root.stepTime(root.addEndTime, 5)
                        }
                        TimeField {
                            id: endMinInput
                            value: root.addEndTime % 60
                            highest: 59
                            onEdited: typed => root.addEndTime += typed - root.addEndTime % 60
                        }
                        DActionButton {
                            anchors.horizontalCenter: parent.horizontalCenter
                            iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20
                            iconColor: Theme.withAlpha(Theme.surfaceText, 0.5)
                            onClicked: root.addEndTime = root.stepTime(root.addEndTime, -5)
                        }
                    }
                }

                // Add error message
                StyledText {
                    text: root.addError
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.error
                    visible: root.addError !== ""
                    width: parent.width
                    wrapMode: Text.WordWrap
                }

                // Submit button
                Rectangle {
                    width: 80
                    height: 32
                    radius: Theme.cornerRadius
                    color: mouseSubmit.containsMouse ? Theme.withAlpha(Theme.primary, 0.85) : Theme.primary

                    StyledText {
                        text: "Add"
                        font.pixelSize: Theme.fontSizeMedium
                        font.weight: Font.Medium
                        color: Theme.primaryText
                        anchors.centerIn: parent
                    }

                    MouseArea {
                        id: mouseSubmit
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: {
                            const fields = [startHourInput, startMinInput, endHourInput, endMinInput];
                            if (!root.addAllDay && fields.some(f => f.text === ""))
                                root.addError = "Enter the whole time first.";
                            else
                                root.addEvent();
                        }
                    }
                }
            }

            // ── Edit event form ───────────────────────────────────────
            Column {
                width: parent.width
                spacing: Theme.spacingS
                visible: root.showEditForm && root.editEvent !== null

                // Header with back button
                Row {
                    spacing: Theme.spacingS
                    width: parent.width

                    Rectangle {
                        width: 28; height: 28
                        radius: Theme.cornerRadius
                        color: editBackArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"

                        DIcon {
                            anchors.centerIn: parent
                            name: "arrow_back"
                            size: 14
                            color: Theme.primary
                        }

                        MouseArea {
                            id: editBackArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: { root.showEditForm = false; root.editEvent = null; }
                        }
                    }

                    StyledText {
                        text: "Edit Event"
                        font.pixelSize: Theme.fontSizeMedium
                        font.weight: Font.Bold
                        color: Theme.surfaceText
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }

                // Calendar name (read-only display)
                StyledText {
                    text: root.editEvent ? root.calendarName(root.editEvent) : ""
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                }

                // Title
                TextInput {
                    width: parent.width
                    height: 32
                    text: root.editTitle
                    color: Theme.surfaceText
                    font.pixelSize: Theme.fontSizeMedium
                    clip: true
                    onTextChanged: root.editTitle = text

                    Rectangle {
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        radius: Theme.cornerRadius
                        z: -1
                    }

                    leftPadding: Theme.spacingS
                    verticalAlignment: TextInput.AlignVCenter
                }

                // Location
                TextInput {
                    width: parent.width
                    height: 32
                    text: root.editLocation
                    color: Theme.surfaceText
                    font.pixelSize: Theme.fontSizeMedium
                    clip: true
                    onTextChanged: root.editLocation = text

                    Rectangle {
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        radius: Theme.cornerRadius
                        z: -1
                    }

                    Text {
                        text: "Location (optional)"
                        color: Theme.withAlpha(Theme.surfaceText, 0.3)
                        font.pixelSize: Theme.fontSizeMedium
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: parent.left
                        anchors.leftMargin: Theme.spacingS
                        visible: root.editLocation === ""
                    }

                    leftPadding: Theme.spacingS
                    verticalAlignment: TextInput.AlignVCenter
                }

                Column {
                    width: parent.width
                    spacing: Theme.spacingXS

                    StyledText {
                        text: "Details"
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                    }

                    TextEdit {
                        width: parent.width
                        height: Math.max(96, contentHeight + Theme.spacingM)
                        text: root.editDescription
                        color: Theme.surfaceText
                        font.pixelSize: Theme.fontSizeMedium
                        wrapMode: TextEdit.Wrap
                        selectByMouse: true
                        onTextChanged: root.editDescription = text

                        Rectangle {
                            anchors.fill: parent
                            color: "transparent"
                            border.width: 1
                            border.color: Theme.withAlpha(Theme.surfaceText, 0.3)
                            radius: Theme.cornerRadius
                            z: -1
                        }

                        Text {
                            text: "Optional event details"
                            color: Theme.withAlpha(Theme.surfaceText, 0.3)
                            font.pixelSize: Theme.fontSizeMedium
                            anchors.top: parent.top
                            anchors.topMargin: Theme.spacingS
                            anchors.left: parent.left
                            anchors.leftMargin: Theme.spacingS
                            visible: root.editDescription === ""
                        }

                        leftPadding: Theme.spacingS
                        rightPadding: Theme.spacingS
                        topPadding: Theme.spacingS
                        bottomPadding: Theme.spacingS
                    }
                }

                // Calendar grid for edit
                Column {
                    width: parent.width
                    spacing: Theme.spacingXS

                    Row {
                        width: parent.width
                        height: 28

                        Rectangle {
                            width: 28; height: 28
                            radius: Theme.cornerRadius
                            color: editPrevMonth.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"
                            DIcon { anchors.centerIn: parent; name: "chevron_left"; size: 14; color: Theme.primary }
                            MouseArea {
                                id: editPrevMonth; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                                onClicked: root.moveEditStart(root.editStartDay.getFullYear(), root.editStartDay.getMonth() - 1, root.editStartDay.getDate())
                            }
                        }

                        StyledText {
                            width: parent.width - 56; height: 28
                            text: root.editStartDay.toLocaleDateString(Qt.locale(), "MMMM yyyy")
                            font.pixelSize: Theme.fontSizeMedium; font.weight: Font.Medium
                            color: Theme.surfaceText
                            horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter
                        }

                        Rectangle {
                            width: 28; height: 28
                            radius: Theme.cornerRadius
                            color: editNextMonth.containsMouse ? Theme.withAlpha(Theme.primary, 0.12) : "transparent"
                            DIcon { anchors.centerIn: parent; name: "chevron_right"; size: 14; color: Theme.primary }
                            MouseArea {
                                id: editNextMonth; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                                onClicked: root.moveEditStart(root.editStartDay.getFullYear(), root.editStartDay.getMonth() + 1, root.editStartDay.getDate())
                            }
                        }
                    }

                    Row {
                        width: parent.width; height: 18
                        Repeater {
                            model: {
                                var days = []; var loc = Qt.locale(); var qtFirst = loc.firstDayOfWeek;
                                for (var i = 0; i < 7; ++i) { var qtDay = ((qtFirst - 1 + i) % 7) + 1; days.push(loc.dayName(qtDay, Locale.ShortFormat)); }
                                return days;
                            }
                            Rectangle {
                                width: parent.width / 7; height: 18; color: "transparent"
                                StyledText { anchors.centerIn: parent; text: modelData; font.pixelSize: 10; color: Theme.withAlpha(Theme.surfaceText, 0.6); font.weight: Font.Medium }
                            }
                        }
                    }

                    Grid {
                        id: editDateGrid
                        width: parent.width; columns: 7; rows: 6

                        property int displayMonth: root.editStartDay.getMonth()
                        property int displayYear: root.editStartDay.getFullYear()
                        property date firstDay: {
                            var firstOfMonth = new Date(displayYear, displayMonth, 1, 12);
                            var jsFirst = (Qt.locale().firstDayOfWeek) % 7;
                            var dow = firstOfMonth.getDay();
                            var diff = (dow - jsFirst + 7) % 7;
                            var d = new Date(firstOfMonth); d.setDate(d.getDate() - diff); return d;
                        }

                        Repeater {
                            model: 42
                            Rectangle {
                                property date dayDate: { var d = new Date(editDateGrid.firstDay); d.setDate(d.getDate() + index); return d; }
                                property bool isCurrentMonth: dayDate.getMonth() === editDateGrid.displayMonth
                                property bool isToday: dayDate.toDateString() === new Date().toDateString()
                                property bool isSelected: dayDate.toDateString() === root.editStartDay.toDateString()

                                width: editDateGrid.width / 7; height: 28; color: "transparent"

                                Rectangle {
                                    anchors.centerIn: parent; width: 24; height: 24; radius: 12
                                    color: isSelected ? Theme.primary : isToday ? Theme.withAlpha(Theme.primary, 0.12) : editDayArea.containsMouse ? Theme.withAlpha(Theme.primary, 0.08) : "transparent"
                                    StyledText {
                                        anchors.centerIn: parent; text: dayDate.getDate(); font.pixelSize: 11
                                        color: isSelected ? Theme.primaryText : isToday ? Theme.primary : isCurrentMonth ? Theme.surfaceText : Theme.withAlpha(Theme.surfaceText, 0.35)
                                        font.weight: (isToday || isSelected) ? Font.Medium : Font.Normal
                                    }
                                }
                                MouseArea {
                                    id: editDayArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                                    onClicked: root.moveEditStart(dayDate.getFullYear(), dayDate.getMonth(), dayDate.getDate())
                                }
                            }
                        }
                    }

                    // All-day toggle
                    Row {
                        spacing: Theme.spacingS
                        anchors.horizontalCenter: parent.horizontalCenter
                        Rectangle {
                            width: editAlldayLabel.width + Theme.spacingM * 2; height: 28
                            radius: Theme.cornerRadius
                            color: root.editAllDay ? Theme.withAlpha(Theme.primary, 0.2) : Theme.surfaceContainerHigh
                            StyledText { id: editAlldayLabel; text: "All day"; font.pixelSize: Theme.fontSizeSmall; color: root.editAllDay ? Theme.primary : Theme.surfaceVariantText; anchors.centerIn: parent }
                            MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: root.editAllDay = !root.editAllDay }
                        }
                    }
                }

                // Edit time pickers
                Row {
                    spacing: Theme.spacingXS
                    anchors.horizontalCenter: parent.horizontalCenter
                    visible: !root.editAllDay

                    StyledText { text: "Start"; font.pixelSize: Theme.fontSizeSmall; color: Theme.surfaceVariantText; anchors.verticalCenter: parent.verticalCenter }

                    Column {
                        spacing: 2
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.editStartTime = root.stepTime(root.editStartTime, 60) }
                        TimeField {
                            id: editStartHourInput
                            value: Math.floor(root.editStartTime / 60)
                            highest: 23
                            next: editStartMinInput
                            onEdited: typed => root.editStartTime = typed * 60 + root.editStartTime % 60
                        }
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.editStartTime = root.stepTime(root.editStartTime, -60) }
                    }

                    StyledText { text: ":"; font.pixelSize: Theme.fontSizeSmall; color: Theme.surfaceText; anchors.verticalCenter: parent.verticalCenter }

                    Column {
                        spacing: 2
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.editStartTime = root.stepTime(root.editStartTime, 5) }
                        TimeField {
                            id: editStartMinInput
                            value: root.editStartTime % 60
                            highest: 59
                            next: editEndHourInput
                            onEdited: typed => root.editStartTime += typed - root.editStartTime % 60
                        }
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.editStartTime = root.stepTime(root.editStartTime, -5) }
                    }

                    Item { width: Theme.spacingS; height: 1 }

                    StyledText { text: "End"; font.pixelSize: Theme.fontSizeSmall; color: Theme.surfaceVariantText; anchors.verticalCenter: parent.verticalCenter }

                    Column {
                        spacing: 2
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.stepEditEnd(60) }
                        TimeField {
                            id: editEndHourInput
                            value: Math.floor(root.editEndTime / 60)
                            highest: 23
                            next: editEndMinInput
                            onEdited: typed => root.editEndTime = typed * 60 + root.editEndTime % 60
                        }
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.stepEditEnd(-60) }
                    }

                    StyledText { text: ":"; font.pixelSize: Theme.fontSizeSmall; color: Theme.surfaceText; anchors.verticalCenter: parent.verticalCenter }

                    Column {
                        spacing: 2
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_up"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.stepEditEnd(5) }
                        TimeField {
                            id: editEndMinInput
                            value: root.editEndTime % 60
                            highest: 59
                            onEdited: typed => root.editEndTime += typed - root.editEndTime % 60
                        }
                        DActionButton { anchors.horizontalCenter: parent.horizontalCenter; iconName: "keyboard_arrow_down"; iconSize: 12; buttonSize: 20; iconColor: Theme.withAlpha(Theme.surfaceText, 0.5); onClicked: root.stepEditEnd(-5) }
                    }
                }

                // End day, if it is not the start day
                StyledText {
                    text: root.editEndDayText()
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                    visible: text !== ""
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.WordWrap
                }

                // Edit error message
                StyledText {
                    text: root.editError
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.error
                    visible: root.editError !== ""
                    width: parent.width
                    wrapMode: Text.WordWrap
                }

                // Save and Delete buttons
                Row {
                    spacing: Theme.spacingM

                    Rectangle {
                        width: 80; height: 32
                        radius: Theme.cornerRadius
                        color: mouseSave.containsMouse ? Theme.withAlpha(Theme.primary, 0.85) : Theme.primary
                        StyledText { text: "Save"; font.pixelSize: Theme.fontSizeMedium; font.weight: Font.Medium; color: Theme.primaryText; anchors.centerIn: parent }
                        MouseArea {
                            id: mouseSave
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                const fields = [editStartHourInput, editStartMinInput, editEndHourInput, editEndMinInput];
                                if (!root.editAllDay && fields.some(f => f.text === ""))
                                    root.editError = "Enter the whole time first.";
                                else
                                    root.saveEdit();
                            }
                        }
                    }

                    Rectangle {
                        width: 80; height: 32
                        radius: Theme.cornerRadius
                        color: mouseDelete.containsMouse ? Theme.withAlpha(Theme.error, 0.3) : Theme.withAlpha(Theme.error, 0.15)
                        StyledText { text: "Delete"; font.pixelSize: Theme.fontSizeMedium; font.weight: Font.Medium; color: Theme.error; anchors.centerIn: parent }
                        MouseArea { id: mouseDelete; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.deleteEvent() }
                    }
                }
            }

            // ── Grouped events ──────────────────────────────────────
            Column {
                width: parent.width
                spacing: Theme.spacingM
                visible: !root.isLoading && !root.hasError && root.visibleEvents().length > 0 && !root.showEditForm

                Repeater {
                    model: root.groupedEvents()

                    Column {
                        width: parent.width
                        spacing: Theme.spacingS

                        StyledText {
                            text: root.formatDateHeader(modelData.date)
                            font.pixelSize: Theme.fontSizeMedium
                            font.weight: Font.Bold
                            color: Theme.primary
                        }

                        Repeater {
                            model: modelData.events

                            StyledRect {
                                width: parent.width
                                height: eventCol.height + Theme.spacingM * 2
                                radius: Theme.cornerRadius
                                color: eventClickArea.containsMouse
                                    ? Theme.withAlpha(Theme.primary, 0.12)
                                    : Theme.surfaceContainerHigh

                                Column {
                                    id: eventCol
                                    anchors.left: parent.left
                                    anchors.leftMargin: Theme.spacingM
                                    anchors.right: parent.right
                                    anchors.rightMargin: Theme.spacingM
                                    anchors.verticalCenter: parent.verticalCenter
                                    spacing: Theme.spacingXS

                                    StyledText {
                                        text: modelData.title
                                        color: Theme.surfaceText
                                        font.pixelSize: Theme.fontSizeMedium
                                        font.weight: Font.Medium
                                        width: parent.width
                                        elide: Text.ElideRight
                                    }

                                    StyledText {
                                        text: {
                                            if (modelData.allDay) return "All day";
                                            var start = root.formatEventTime(modelData);
                                            var end = root.formatEventEndTime(modelData);
                                            return end ? (start + " \u2013 " + end) : start;
                                        }
                                        color: Theme.surfaceVariantText
                                        font.pixelSize: Theme.fontSizeSmall
                                    }

                                    StyledText {
                                        text: modelData.location
                                        color: Theme.surfaceVariantText
                                        font.pixelSize: Theme.fontSizeSmall
                                        visible: root.showLocation && (modelData.location || "") !== ""
                                        width: parent.width
                                        elide: Text.ElideRight
                                    }

                                    StyledText {
                                        text: modelData.description
                                        color: Theme.surfaceVariantText
                                        font.pixelSize: Theme.fontSizeSmall
                                        visible: root.showDescription && (modelData.description || "") !== ""
                                        width: parent.width
                                        wrapMode: Text.WordWrap
                                        maximumLineCount: 2
                                        elide: Text.ElideRight
                                    }

                                    Row {
                                        id: meetLinkRow
                                        spacing: Theme.spacingXS
                                        visible: root.showMeetLink && (modelData.meetLink || "") !== ""
                                        width: parent.width

                                        StyledText {
                                            text: "Join Meet"
                                            color: Theme.primary
                                            font.pixelSize: Theme.fontSizeSmall
                                            font.weight: Font.Medium
                                        }
                                    }

                                    StyledText {
                                        text: (modelData.rsvpAccepted || 0) + "/" + (modelData.rsvpTotal || 0) + " accepted"
                                        color: Theme.surfaceVariantText
                                        font.pixelSize: Theme.fontSizeSmall
                                        visible: root.showRsvp && (modelData.rsvpTotal || 0) > 0
                                        width: parent.width
                                        elide: Text.ElideRight
                                    }

                                    StyledText {
                                        text: root.calendarName(modelData)
                                        color: Theme.surfaceVariantText
                                        font.pixelSize: Theme.fontSizeSmall
                                        visible: root.showCalendarName && root.calendarName(modelData) !== ""
                                        width: parent.width
                                        elide: Text.ElideRight
                                    }
                                }

                                MouseArea {
                                    id: eventClickArea
                                    anchors.fill: parent
                                    hoverEnabled: true
                                    cursorShape: modelData.filename ? Qt.PointingHandCursor : Qt.ArrowCursor
                                    onClicked: {
                                        if (modelData.filename) root.openEditForm(modelData);
                                    }
                                }

                                MouseArea {
                                    x: meetLinkRow.parent.x + meetLinkRow.x
                                    y: meetLinkRow.parent.y + meetLinkRow.y
                                    width: meetLinkRow.width
                                    height: meetLinkRow.height
                                    visible: meetLinkRow.visible
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: {
                                        var link = modelData.meetLink || "";
                                        if (link.toLowerCase().indexOf("https://") === 0)
                                            Qt.openUrlExternally(link);
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        }
        }
    }

    popoutWidth: 380
    popoutHeight: 620
}

import {useCallback, useEffect, useRef, useState} from "react";
import {api, errText, on, type HistoryEntry, type ProfilesFolderInfo, type ImportResult, type UpdateInfo} from "./api";
import {AppDetail} from "./components/AppDetail";
import {Icon, type IconName} from "./components/Icon";
import {ScanProgress, type ScanKind} from "./components/ScanProgress";
import {CodeDialog, ConfirmDialog, NameDialog, RunModal, Segmented, SettingsDialog, Tour, stepKey, type RunState} from "./components/Modals";
import {Palette, type PaletteItem} from "./components/Palette";
import {rank} from "./lib/palette";
import {POPULAR} from "./views/Catalog";
import {IconsContext, loadIcons, type IconIndex} from "./lib/icons";
import {reportMarkdown, type HealthLink, type HealthResult} from "./lib/health";
import {getLang, resolveLang, setLang, t} from "./lib/i18n";
import {profileText} from "./lib/profileText";
import {kitError} from "./lib/kit";
import {
    applyEvent, selectionProfile, uniqueProfile,
    type App as CatalogApp, type Profile, type ProfileInfo, type State, type UpgradeInfo,
} from "./lib/model";
import * as prefs from "./lib/settings";
import {pendingUpgrades} from "./lib/updates";
import logo from "./logo.svg";
import {Catalog} from "./views/Catalog";
import {startTask, type TaskHandle, type TaskKind} from "./lib/taskStore";
import {trackHealth} from "./lib/healthTasks";
import {Health} from "./views/Health";
import {Backup} from "./views/Backup";
import {Games} from "./views/Games";
import {LauncherSetup} from "./views/LauncherSetup";
import {Widgets} from "./views/Widgets";
import {Developer} from "./views/Developer";
import {Privacy} from "./views/Privacy";
import {Startup} from "./views/Startup";
import {Uninstall} from "./views/Uninstall";
import {Storage} from "./views/Storage";
import {Home} from "./views/Home";
import {Profiles} from "./views/Profiles";
import {historyError} from "./views/History";
import {Updates} from "./views/Updates";

type Tab = "home" | "profiles" | "catalog" | "updates" | "health" | "backup" | "games" | "storage" | "startup" | "developer" | "privacy" | "uninstall" | "launcher" | "widgets";

interface Runner {
    /** Called when the person confirms the plan. */
    start: () => Promise<void>;
    /** Called once when the dialog is closed: whether it ran, and which steps failed. */
    done?: (outcome: { ran: boolean; failed: string[] }) => void;
    profile?: Profile;
    /** Which page lists the run in its Tasks list; installs when absent. */
    kind?: TaskKind;
    /** Runs after the plan finishes, to refresh what the screen shows. */
    after?: () => void;
}

// Go names runs that have no profile by what they do; show that in the person's language.
const pendingTitle = (title: string) => (title === "updates" ? t("run.updateTitle") : title === "uninstall" ? t("detail.uninstall") : title);

const NAV_ICON: Record<Tab, IconName> = {home: "home", profiles: "layers", catalog: "grid", updates: "download", health: "pulse", backup: "archive", games: "gamepad", storage: "disk", startup: "rocket", developer: "code", privacy: "lock", uninstall: "trash", launcher: "grid", widgets: "board"};

function tourSeen(): boolean {
    try { return localStorage.getItem("winforge.tour") === "1"; } catch { return true; }
}

export default function App() {
    const [state, setState] = useState<State | null>(null);
    const [tab, setTab] = useState<Tab>("home");
    const [busy, setBusy] = useState(true);
    const [toast, setToast] = useState<string | null>(null);
    const [selection, setSelection] = useState<Set<string>>(new Set());
    const [focusProfile, setFocusProfile] = useState<string | null>(null);
    const [category, setCategory] = useState("");
    const [run, setRun] = useState<RunState | null>(null);
    const [runner, setRunner] = useState<Runner | null>(null);
    const runnerRef = useRef<Runner | null>(null);
    runnerRef.current = runner;
    const starting = useRef(false);
    const [naming, setNaming] = useState<null | { title: string; initial: string; onOk: (n: string) => void }>(null);
    const [settings, setSettings] = useState<prefs.Settings>(prefs.load);
    const [showSettings, setShowSettings] = useState(false);
    const [showPalette, setShowPalette] = useState(false);
    const [catalogSeed, setCatalogSeed] = useState<{ q: string; n: number } | null>(null);
    const [folder, setFolder] = useState<ProfilesFolderInfo | null>(null);
    // A folder the person picked and has not confirmed yet, and whether to copy the profiles into it.
    const [pendingFolder, setPendingFolder] = useState<string | null>(null);
    const [copyProfiles, setCopyProfiles] = useState(true);
    const [update, setUpdate] = useState<UpdateInfo | null>(null);
    const [updating, setUpdating] = useState<{ done: number; total: number } | null>(null);
    const [upgrades, setUpgrades] = useState<UpgradeInfo[] | null>(null);
    const [upgradesBusy, setUpgradesBusy] = useState(false);
    // What counts as waiting: updates the person chose to hide are listed apart and not counted.
    const pending = pendingUpgrades(upgrades);
    const [health, setHealth] = useState<HealthResult | null>(null);
    const [healthBusy, setHealthBusy] = useState(false);
    const [healthUpdBusy, setHealthUpdBusy] = useState(false);
    const [icons, setIcons] = useState<IconIndex>({});
    const [detail, setDetail] = useState<CatalogApp | null>(null);
    const [codeDialog, setCodeDialog] = useState(false);
    const [restartAsk, setRestartAsk] = useState(false);
    const [storageTick, setStorageTick] = useState(0);
    const [developerTick, setDeveloperTick] = useState(0);
    const [historyTick, setHistoryTick] = useState(0); // bumped when a run ends, so the history is read again
    const [restarting, setRestarting] = useState(false);
    const [showTour, setShowTour] = useState(() => !tourSeen());
    const advanced = settings.detail === "advanced";
    const closeTour = () => {
        setShowTour(false);
        try { localStorage.setItem("winforge.tour", "1"); } catch { /* shown again next time */ }
    };
    useEffect(() => { void loadIcons().then(setIcons); }, []);

    // The language is applied during render so every child translates with it.
    setLang(resolveLang(settings.language, navigator.language));
    useEffect(() => { document.documentElement.lang = resolveLang(settings.language, navigator.language); }, [settings.language]);
    // The scheduled run has no window: it words its notification in the language kept here, and a click on
    // that notification starts WinForge with a link that opens the Updates page.
    useEffect(() => { api.AutoSetLanguage(resolveLang(settings.language, navigator.language)).catch(() => { /* only matters once the schedule is on */ }); }, [settings.language]);
    const preferenceWrite = useRef(Promise.resolve());
    useEffect(() => {
        preferenceWrite.current = preferenceWrite.current
            .then(() => api.HubSetPreferences(settings.language, settings.theme))
            .catch(() => { /* The main window keeps its local preferences. */ });
    }, [settings.language, settings.theme]);
    useEffect(() => {
        let pending = true;
        const open = (target: string) => {
            if (target === "launcher") {
                setShowTour(false);
                setShowSettings(false);
                setShowPalette(false);
                go(target);
            } else if (target === "updates") {
                go(target);
            }
        };
        const off = on.launchTarget((target) => { pending = false; open(target); });
        void api.LaunchTarget().then((target) => { if (pending) open(target); }).catch(() => {});
        return () => { pending = false; off(); };
    }, []); // eslint-disable-line react-hooks/exhaustive-deps

    const toastTimer = useRef<number>(0);
    const say = useCallback((m: string) => {
        setToast(m);
        window.clearTimeout(toastTimer.current);
        toastTimer.current = window.setTimeout(() => setToast(null), 5000);
    }, []);
    // Fire-and-forget calls still report failure instead of failing silently.
    const safe = useCallback((p: Promise<unknown>) => { p.catch((e) => say(errText(e))); }, [say]);

    // Anything that escapes a handler becomes a message, never a dead button.
    useEffect(() => {
        const rejected = (e: PromiseRejectionEvent) => { e.preventDefault(); say(errText(e.reason)); };
        // "ResizeObserver loop..." is a harmless browser notice, not a failure.
        const failed = (e: ErrorEvent) => { if (!/ResizeObserver/i.test(e.message)) say(e.message || "Error"); };
        window.addEventListener("unhandledrejection", rejected);
        window.addEventListener("error", failed);
        return () => { window.removeEventListener("unhandledrejection", rejected); window.removeEventListener("error", failed); };
    }, [say]);

    // The stage each running scan reported last, so a slow scan shows what it is doing.
    const [scanStep, setScanStep] = useState<Partial<Record<ScanKind, string | null>>>({});
    useEffect(() => on.scan((e) => setScanStep((s) => ({...s, [e.scan]: e.step}))), []);

    const refresh = useCallback(async () => {
        setBusy(true);
        setScanStep((s) => ({...s, pc: null}));
        try { setState(await api.GetState()); } catch (e) { say(errText(e)); } finally { setBusy(false); }
    }, [say]);
    useEffect(() => { void refresh(); }, [refresh]);

    const checkUpgrades = useCallback(async () => {
        setUpgradesBusy(true);
        try { setUpgrades(await api.Upgrades()); } catch (e) { say(errText(e)); } finally { setUpgradesBusy(false); }
    }, [say]);

    // Where profiles are kept is read when Settings opens, so it is never stale after a change from elsewhere.
    useEffect(() => {
        if (!showSettings) return;
        api.ProfilesFolder().then(setFolder).catch((e) => say(errText(e)));
    }, [showSettings, say]);
    const pickFolder = async () => {
        try {
            const dir = await api.PickFolder();
            if (dir) { setCopyProfiles(true); setPendingFolder(dir); }
        } catch (e) { say(errText(e)); }
    };
    const confirmFolder = async () => {
        const dir = pendingFolder;
        if (!dir) return;
        try {
            const r = await api.SetProfilesFolder(dir, copyProfiles);
            setFolder(r.info);
            say(t("folder.done", {path: r.info.path}) + (copyProfiles ? " " + t("folder.copied", {copied: r.copied, skipped: r.skipped}) : ""));
            await refresh(); // the profiles on screen are the new folder's
        } catch (e) { say(errText(e)); }
    };
    const resetFolder = async () => {
        try {
            setFolder(await api.ResetProfilesFolder());
            say(t("folder.resetDone"));
            await refresh();
        } catch (e) { say(errText(e)); }
    };

    // Hiding an update, or bringing it back, never asks winget again: the backend answers from the last check.
    const ignoreUpdate = async (id: string, c: { mode: "always" | "version" | "until"; days?: number }) => {
        try {
            setUpgrades(await api.IgnoreUpdate(id, c.mode, c.days ?? 0));
            say(t("updates.hiddenToast", {name: byId.get(id)?.name ?? id}));
        } catch (e) { say(errText(e)); }
    };
    const stopIgnoring = async (id: string) => {
        try {
            setUpgrades(await api.StopIgnoringUpdate(id));
            say(t("updates.shownToast", {name: byId.get(id)?.name ?? id}));
        } catch (e) { say(errText(e)); }
    };

    const scanHealth = useCallback(async () => {
        setHealthBusy(true);
        setScanStep((s) => ({...s, health: null}));
        try { setHealth(await trackHealth("scan", () => api.HealthScan())); } catch (e) { say(errText(e)); } finally { setHealthBusy(false); }
    }, [say]);

    const healthUpdates = useCallback(async () => {
        setHealthUpdBusy(true);
        try { setHealth(await trackHealth("updates", () => api.HealthUpdates())); } catch (e) { say(errText(e)); } finally { setHealthUpdBusy(false); }
    }, [say]);

    const exportHealth = async () => {
        if (!health) return;
        const md = reportMarkdown(health, {
            title: t("health.title"), checks: t("health.checks"), drivers: t("health.drivers"), updates: t("health.updates"),
            group: (g) => t(`group.${g}` as "group.firmware"),
        });
        try {
            const path = await api.SaveTextFile("winforge-pc-health.md", md);
            if (path) say(t("health.exported", {path}));
        } catch (e) { say(errText(e)); }
    };

    const openLink = (l: HealthLink) => { api.OpenLink(l.url).catch((e) => say(errText(e))); };

    const checkUpdate = useCallback(async (announce: boolean) => {
        try {
            const u = await api.CheckUpdate();
            setUpdate(u.available ? u : null);
            if (announce) say(u.available ? t("banner.available", {v: u.latest, c: u.current}) : t("toast.upToDate"));
        } catch (e) { if (announce) say(errText(e)); }
    }, [say]);
    useEffect(() => { if (settings.checkUpdates) void checkUpdate(false); }, []); // once, at startup
    useEffect(() => on.progress(setUpdating), []);

    useEffect(() => {
        const mq = window.matchMedia("(prefers-color-scheme: dark)");
        const paint = () => prefs.apply(settings, document.documentElement, mq.matches);
        paint();
        prefs.save(settings);
        mq.addEventListener("change", paint);
        return () => mq.removeEventListener("change", paint);
    }, [settings]);

    // Every install run (profile, pending, kit, one app) is also kept in the task list, so its progress and
    // how it ended can be seen from the Catalog page too, not only from the run window.
    const runTask = useRef<TaskHandle | null>(null);
    useEffect(() => {
        if (run?.running && !runTask.current) runTask.current = startTask(runner?.kind ?? "install", run.title);
        const h = runTask.current;
        if (!h) return;
        if (run?.running) {
            const last = run.log.length > 0 ? run.log[run.log.length - 1] : undefined;
            const total = run.plan.steps.length;
            const done = Object.values(run.status).filter((v) => v === "ok" || v === "failed" || v === "skipped").length;
            h.update({live: last, fraction: total > 0 ? Math.min(1, done / total) : undefined});
            return;
        }
        runTask.current = null;
        if (!run) h.cancelled();
        else if (run.failed === null) h.fail(t("tasks.sum.interrupted"));
        else if (run.failed.length > 0) h.fail(t("tasks.sum.failed", {n: run.failed.length}));
        else h.done(t("tasks.sum.ok"));
    }, [run]); // eslint-disable-line react-hooks/exhaustive-deps -- the runner is set together with the run

    // Installation events feed the open run.
    useEffect(() => {
        const offEvent = on.install((e) => {
            setRun((r) => {
                if (!r) return r;
                const key = stepKey(e.step);
                const log = e.status === "output" && e.line ? [...r.log.slice(-400), `${e.step.id}  ${e.line}`]
                    : e.error ? [...r.log, `${e.step.id}  ${e.status}: ${e.error}`] : r.log;
                return {
                    ...r, log, status: {...r.status, [key]: applyEvent(r.status[key] ?? "pending", e)},
                    reasons: e.status === "failed" && e.reason ? {...r.reasons, [key]: e.reason} : r.reasons,
                    percent: e.status === "output" && e.percent ? {...r.percent, [key]: e.percent} : e.status === "ok" || e.status === "failed" ? {...r.percent, [key]: 0} : r.percent,
                    reboot: r.reboot || e.reason === "reboot" || (e.status === "failed" && e.reason === "reboot"),
                };
            });
        });
        const offDone = on.done((failed) => {
            setRun((r) => (r ? {...r, running: false, failed: failed ?? []} : r));
            void refresh();
            runnerRef.current?.after?.();
        });
        return () => { offEvent(); offDone(); };
    }, [refresh]);

    const openRun = (title: string, plan: RunState["plan"], rn: Runner) => {
        if (plan.steps.length === 0) return say(t("toast.nothing"));
        setRunner(rn);
        setRun({title, plan, status: {}, log: [], reasons: {}, percent: {}, reboot: false, running: false, failed: null, startedAt: null, canScript: !!rn.profile});
    };

    const startProfile = async (profile: Profile, done?: Runner["done"]) => {
        if (starting.current) return; // a second click while the plan is being worked out
        starting.current = true;
        try {
            const plan = await api.Plan(profile);
            const info = state?.profiles.find((x) => x.id === profile.id);
            const name = info?.builtin && info.name === profile.name ? profileText(info, getLang()).name : profile.name;
            if (plan.steps.length === 0) done?.({ran: false, failed: []}); // nothing to wait for
            openRun(t("run.install", {name}), plan, {profile, start: () => api.Apply(profile), done});
        } catch (e) { say(errText(e)); done?.({ran: false, failed: []}); } finally { starting.current = false; }
    };

    const startUpgrades = async (ids: string[]) => {
        if (starting.current) return;
        starting.current = true;
        try {
            const plan = await api.PlanUpgrades(ids);
            openRun(t("run.updateTitle"), plan, {start: () => api.ApplyUpgrades(ids), after: () => { void checkUpgrades(); setHistoryTick((n) => n + 1); }});
        } catch (e) { say(errText(e)); } finally { starting.current = false; }
    };

    // Going back to an earlier version runs through the same window as an install; the backend builds
    // the plan itself from the history entry, so only its id travels.
    const startRollback = async (e: HistoryEntry, skipNewer: boolean) => {
        if (starting.current) return;
        starting.current = true;
        const name = byId.get(e.app)?.name ?? e.name;
        try {
            const plan = await api.HistoryRollbackPlan(e.id);
            openRun(t("hist.runTitle", {name, version: e.from}), plan, {
                start: async () => {
                    try { await api.HistoryRollback(e.id, skipNewer); } catch (err) {
                        const h = historyError(err, name);
                        if (h.refresh) setHistoryTick((n) => n + 1);
                        throw new Error(h.text);
                    }
                },
                after: () => { void checkUpgrades(); setHistoryTick((n) => n + 1); },
            });
        } catch (err) {
            const h = historyError(err, name);
            say(h.text);
            if (h.refresh) setHistoryTick((n) => n + 1);
        } finally { starting.current = false; }
    };

    // Picks up what the last run left undone (failed or never reached). With
    // review=false it starts at once: the person already said "retry".
    const resume = async (review: boolean) => {
        if (starting.current) return;
        starting.current = true;
        try {
            const plan = await api.PlanPending();
            if (plan.steps.length === 0) { say(t("toast.nothing")); return; }
            const rn: Runner = {start: () => api.ResumePending()};
            const title = state?.pending?.title ?? t("pending.title");
            setRunner(rn);
            const fresh = {title, plan, status: {}, log: [], reasons: {}, percent: {}, reboot: false, running: false, failed: null, startedAt: null, canScript: false};
            if (review) { setRun(fresh); return; }
            setRun({...fresh, running: true, startedAt: Date.now()});
            await rn.start();
        } catch (e) {
            say(errText(e));
            setRun((r) => (r ? {...r, running: false, failed: null, startedAt: null} : r));
        } finally { starting.current = false; }
    };

    // Removing one app from its detail panel goes the same way as the Uninstall page: the PC is scanned again
    // afterwards, so the result is checked and the app shows up there for a leftovers review.
    const startUninstall = (a: CatalogApp) => startUninstallMany([{id: a.id, name: a.name}]);

    // The Uninstall page: a run of uninstalls is checked by scanning the PC again once it is over, whether or not
    // the dialog is still open. What the scan finds still installed is said, never assumed gone.
    const [uninstallTick, setUninstallTick] = useState(0);
    const verifying = useRef<string[]>([]);
    useEffect(() => on.done(() => {
        const ids = verifying.current;
        verifying.current = [];
        if (ids.length === 0) return;
        api.UninstallVerify(ids).then((v) => {
            if (v.removed.length > 0) say(t("uninst.removedToast", {names: v.removed.map((x) => x.name).join(", ")}));
            if (v.still.length > 0) say(t("uninst.stillToast", {names: v.still.map((x) => x.name).join(", ")}));
            setUninstallTick((n) => n + 1);
        }).catch((e) => say(errText(e)));
    }), [say]);

    const startUninstallMany = async (list: { id: string; name: string }[]) => {
        if (starting.current || list.length === 0) return;
        starting.current = true;
        try {
            const ids = list.map((a) => a.id);
            const plan = await api.PlanUninstall(ids);
            const title = list.length === 1 ? t("run.uninstallTitle", {name: list[0].name}) : t("uninst.runTitle", {n: list.length});
            openRun(title, plan, {kind: "uninstall", start: async () => { await api.UninstallApps(ids); verifying.current = ids; }});
        } catch (e) { say(errText(e)); } finally { starting.current = false; }
    };

    // Installing from an offline kit goes through the same window. The PC is scanned again when the run is over, so
    // what the installers said is checked, and the kit panel marks what is installed now.
    const [kitTick, setKitTick] = useState(0);
    const kitVerifying = useRef<string[]>([]);
    useEffect(() => on.done(() => {
        const ids = kitVerifying.current;
        kitVerifying.current = [];
        if (ids.length === 0) return;
        api.KitVerify(ids).then((v) => {
            // One message: a second say would replace the first.
            const said = [
                v.installed.length > 0 ? t("kit.toast.installed", {names: v.installed.map((x) => x.name).join(", ")}) : "",
                v.missing.length > 0 ? t("kit.toast.missing", {names: v.missing.map((x) => x.name).join(", ")}) : "",
            ].filter(Boolean).join(" ");
            if (said) say(said);
            setKitTick((n) => n + 1);
        }).catch((e) => say(kitError(e)));
    }), [say]);

    // The person already confirmed in the kit panel, so the run starts at once.
    const startKit = async (ids: string[]) => {
        if (starting.current || ids.length === 0) return;
        starting.current = true;
        try {
            const plan = await api.KitPlan(ids);
            if (plan.steps.length === 0) { say(t("toast.nothing")); return; }
            const rn: Runner = {start: async () => { await api.KitInstall(ids); }};
            setRunner(rn);
            setRun({title: t("kit.install.runTitle", {n: plan.steps.length}), plan, status: {}, log: [], reasons: {}, percent: {}, reboot: false, running: true, failed: null, startedAt: Date.now(), canScript: false});
            kitVerifying.current = ids;
            try { await rn.start(); } catch (e) {
                kitVerifying.current = [];
                say(kitError(e));
                setRun((r) => (r ? {...r, running: false, failed: null, startedAt: null} : r));
            }
        } catch (e) { say(kitError(e)); } finally { starting.current = false; }
    };

    // Repairs run like an install; when they finish the health page is read again.
    // Storage maintenance ("optimize-*") goes through the same runner; the drives are measured again after.
    const startRepair = async (ids: string[]) => {
        if (starting.current) return;
        starting.current = true;
        try {
            const plan = await api.PlanRepairs(ids);
            const optimizing = ids.length > 0 && ids.every((id) => id.startsWith("optimize-"));
            const features = ids.length > 0 && ids.every((id) => id.startsWith("feature-"));
            openRun(t(optimizing ? "run.optimizeTitle" : features ? "run.featureTitle" : "run.repairTitle"), plan, {
                kind: optimizing ? "storage" : features ? "developer" : "health",
                start: () => api.ApplyRepairs(ids),
                after: () => {
                    if (ids.some((id) => !id.startsWith("optimize-") && !id.startsWith("feature-"))) void scanHealth();
                    if (ids.some((id) => id.startsWith("feature-"))) setDeveloperTick((n) => n + 1);
                    if (ids.some((id) => id.startsWith("optimize-"))) setStorageTick((n) => n + 1);
                },
            });
        } catch (e) { say(errText(e)); } finally { starting.current = false; }
    };

    const restartPC = async () => {
        setRestartAsk(false);
        try {
            await api.RestartPC();
            setRestarting(true);
            window.setTimeout(() => setRestarting(false), 30000);
        } catch (e) { say(errText(e)); }
    };
    const cancelRestart = () => { setRestarting(false); api.CancelRestart().catch((e) => say(errText(e))); };

    const retryAdmin = async () => {
        try { await api.RestartAsAdmin(); } catch (e) { say(errText(e)); }
    };

    const setupWinget = async () => {
        try { await api.InstallWinget(); say(t("winget.opened")); await refresh(); } catch (e) { say(errText(e)); }
    };

    const confirmRun = async () => {
        if (!run || !runner || run.running || starting.current) return;
        starting.current = true;
        // Show "running" first: the first events can arrive before the call
        // returns, and a second click must not start a second run.
        setRun({...run, running: true, log: [], status: {}, reasons: {}, percent: {}, reboot: false, failed: null, startedAt: Date.now()});
        try {
            await runner.start();
        } catch (e) {
            say(errText(e));
            setRun((r) => (r ? {...r, running: false, failed: null, startedAt: null} : r));
        } finally { starting.current = false; }
    };

    const closeRun = () => {
        const done = runner?.done;
        const outcome = {ran: run !== null && run.failed !== null, failed: run?.failed ?? []};
        setRun(null);
        setRunner(null);
        done?.(outcome);
    };

    const copyText = async (text: string, done: string) => {
        try { await navigator.clipboard.writeText(text); say(done); } catch (e) { say(errText(e)); }
    };

    const copyLog = async () => {
        try { await navigator.clipboard.writeText(run?.log.join("\n") ?? ""); say(t("run.copied")); } catch (e) { say(errText(e)); }
    };

    // Ids and names of every profile that exists, built-ins included: a new
    // profile must never replace one, nor collide with a built-in id.
    const free = (name: string) => uniqueProfile(name, (state?.profiles ?? []).map((x) => x.id), (state?.profiles ?? []).map((x) => x.name));

    const saveSelection = () => setNaming({
        title: t("dlg.saveSelection"), initial: "",
        onOk: async (typed) => {
            const u = free(typed);
            try {
                await api.SaveProfile({...selectionProfile(selection, u.name), id: u.id, name: u.name});
                setSelection(new Set());
                setTab("profiles");
                await refresh();
                say(t("toast.saved", {name: u.name}));
            } catch (e) { say(errText(e)); }
        },
    });

    const saveFromPC = () => setNaming({
        title: t("dlg.saveFromPC"), initial: "",
        onOk: async (typed) => {
            const u = free(typed);
            try {
                const p = await api.ProfileFromPC(u.id, u.name, false);
                await api.SaveProfile(p);
                await refresh();
                say(t("toast.savedPC", {n: p.apps?.length ?? 0, name: u.name}));
            } catch (e) { say(errText(e)); }
        },
    });

    const saveImported = async (r: ImportResult) => {
        const u = free(r.profile.name);
        await api.SaveProfile({...r.profile, id: u.id, name: u.name});
        await refresh();
        const dropped = r.unknownApps.length + r.unknownRecipes.length;
        say(dropped ? t("toast.importedDropped", {name: u.name, n: dropped}) : t("toast.imported", {name: u.name}));
    };

    const importCode = (code: string) => api.ImportCode(code).then(saveImported).catch((e) => say(errText(e)));

    const importProfile = async () => {
        try {
            const r = await api.ImportProfile();
            if (!r) return;
            await saveImported(r);
        } catch (e) { say(errText(e)); }
    };

    // Ctrl+K (Cmd+K) opens the command palette from any screen, unless a dialog is already open.
    useEffect(() => {
        const key = (e: KeyboardEvent) => {
            if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== "k" || document.querySelector(".overlay, .drawer-overlay")) return;
            e.preventDefault();
            setShowPalette(true);
        };
        window.addEventListener("keydown", key);
        return () => window.removeEventListener("keydown", key);
    }, []);

    const go = (next: Tab) => {
        setTab(next);
        if (next === "catalog") setCategory(""); // the nav always opens the whole catalog
        if (next === "updates" && upgrades === null && !upgradesBusy) void checkUpgrades();
        if (next === "health" && health === null && !healthBusy) void scanHealth();
    };
    const editProfile = (p: ProfileInfo) => { setSelection(new Set(p.resolved)); setCategory(""); setTab("catalog"); };

    const nav: [Tab, string, string | number | null][] = [
        ["home", t("nav.home"), null],
        ["profiles", t("nav.profiles"), state?.profiles.length ?? null],
        ["catalog", t("nav.catalog"), state?.apps.length ?? null],
        ["updates", t("nav.updates"), pending && pending.length > 0 ? pending.length : null],
        ["health", t("nav.health"), health && health.ok < health.total ? health.total - health.ok : null],
        ["storage", t("nav.storage"), null],
        ["startup", t("nav.startup"), null],
        ["developer", t("nav.developer"), null],
        ["privacy", t("nav.privacy"), null],
        ["uninstall", t("nav.uninstall"), null],
        ["games", t("nav.games"), null],
        ["launcher", t("hub.nav"), null],
        ["widgets", t("widgets.nav"), null],
        ["backup", t("nav.backup"), null],
    ];

    const byId = new Map((state?.apps ?? []).map((a) => [a.id, a]));

    // What the palette offers for what has been typed: pages and actions first, then apps and profiles once there is
    // something to look for, and always a way to turn the text into a catalog search.
    const buildPalette = (q: string): PaletteItem[] => {
        const text = q.trim();
        const cmds: (PaletteItem & { keywords?: string })[] = [
            ...nav.map(([id, label]): PaletteItem & { keywords?: string } => ({id: "go-" + id, kind: "go", label, keywords: t("palette.goto", {page: label}), run: () => go(id)})),
            {id: "rescan", kind: "action", label: t("palette.cmd.rescan"), keywords: "refresh reload", run: () => void refresh()},
            {id: "updates", kind: "action", label: t("palette.cmd.updates"), keywords: "upgrade winget", run: () => { setTab("updates"); void checkUpgrades(); }},
            {id: "health", kind: "action", label: t("palette.cmd.health"), keywords: "check drivers bios", run: () => { setTab("health"); void scanHealth(); }},
            {id: "settings", kind: "action", label: t("palette.cmd.settings"), keywords: "theme style dark light language idioma tema", run: () => setShowSettings(true)},
            {id: "guide", kind: "action", label: t("palette.cmd.guide"), keywords: "tour help ayuda", run: () => setShowTour(true)},
            {id: "mode", kind: "action", label: advanced ? t("palette.cmd.simple") : t("palette.cmd.advanced"), keywords: "simple advanced avanzado sencillo",
                run: () => setSettings({...settings, detail: advanced ? "simple" : "advanced"})},
            {id: "selfUpdate", kind: "action", label: t("palette.cmd.selfUpdate"), keywords: "winforge version", run: () => void checkUpdate(true)},
        ];
        // Empty: every page and action, so the whole menu can be browsed. Typing narrows it to the best few.
        const out: PaletteItem[] = rank(cmds, text, text ? 8 : cmds.length);
        if (text.length >= 2) {
            out.push(...rank((state?.apps ?? []).map((a): PaletteItem & { keywords: string } => ({id: "app-" + a.id, kind: "app", label: a.name, keywords: a.id + " " + a.publisher + " " + a.winget, run: () => setDetail(a)})), text, 5));
            out.push(...rank((state?.profiles ?? []).map((pr): PaletteItem & { keywords: string } => {
                const name = profileText(pr, getLang()).name;
                return {id: "profile-" + pr.id, kind: "profile", label: name, keywords: pr.id, run: () => { setFocusProfile(pr.id); setTab("profiles"); }};
            }), text, 3));
            out.push({id: "search", kind: "search", label: t("palette.cmd.search", {q: text}), run: () => { setCategory(""); setCatalogSeed({q: text, n: Date.now()}); setTab("catalog"); }});
        }
        return out;
    };
    // A detail panel shows the live state: it follows rescans and installs.
    const shown = detail ? byId.get(detail.id) ?? detail : null;

    return (
        <IconsContext.Provider value={icons}>
        <div className="shell">
            <nav className="rail" aria-label={t("nav.main")}>
                <div className="brand"><img src={logo} alt="" width={28} height={28}/><span>Win<b>Forge</b></span></div>
                {nav.map(([id, label, count]) => (
                    <button key={id} className={"navitem" + (tab === id ? " on" : "")} aria-current={tab === id ? "page" : undefined} onClick={() => go(id)}>
                        <Icon name={NAV_ICON[id]} size={19}/>
                        <span>{label}</span>
                        {count !== null && <em className="mono">{count}</em>}
                    </button>
                ))}
                <span className="grow"/>
                {state && (
                    <span className={"pill" + (state.admin ? " ok" : "")} title={state.admin ? "" : t("status.userHint")}>
                        {state.admin ? t("status.admin") : t("status.user")}
                    </span>
                )}
                <button className="ghost" disabled={busy} onClick={() => void refresh()}><Icon name="refresh" size={15}/> {busy ? t("rail.scanning") : t("rail.rescan")}</button>
                <div title={t("mode.hint")}>
                    <Segmented value={settings.detail} onChange={(detail) => setSettings({...settings, detail})}
                               options={[["simple", t("mode.simple")], ["advanced", t("mode.advanced")]]}/>
                </div>
                <div className="railfoot">
                    <span className="mono muted">{state?.version}</span>
                    <span>
                        <button className="icon" title={t("tour.help")} aria-label={t("tour.help")} onClick={() => setShowTour(true)}><Icon name="help" size={17}/></button>
                        <button className="icon" title={t("rail.appearance")} aria-label={t("rail.appearance")} onClick={() => setShowSettings(true)}><Icon name="settings" size={17}/></button>
                    </span>
                </div>
            </nav>

            <div className="content">
                {update && (
                    <div className="banner info">
                        <span>{t("banner.available", {v: update.latest, c: update.current})}</span>
                        {updating ? <progress value={updating.done} max={updating.total || undefined}/> : (
                            <>
                                <button className="primary sm" onClick={() => { setUpdating({done: 0, total: 0}); api.InstallUpdate().catch((e) => { setUpdating(null); say(errText(e)); }); }}>{t("banner.now")}</button>
                                <button type="button" className="linkbtn" onClick={() => safe(api.OpenURL(update.url))}>{t("banner.notes")}</button>
                            </>
                        )}
                    </div>
                )}
                {restarting && (
                    <div className="banner warn" role="status">
                        <span className="grow">{t("health.restartedSoon")}</span>
                        <button className="sm" onClick={cancelRestart}>{t("health.restartCancel")}</button>
                    </div>
                )}
                {state && busy && <div className="banner info"><ScanProgress kind="pc" compact current={scanStep.pc ?? null}/></div>}
                {state?.wingetError && (
                    <div className="banner warn">
                        <span className="grow">{state.wingetError}. {t("wingetOnlyDetect")}</span>
                        <button className="sm primary" onClick={() => void setupWinget()}>{t("winget.setup")}</button>
                    </div>
                )}
                {state?.startupError && <div className="banner warn" role="alert"><span className="grow">{state.startupError}</span></div>}
                {state?.pendingSkipped?.length && !run ? <div className="banner info" role="status"><span className="grow">{t("pending.skipped", {ids: state.pendingSkipped.join(", ")})}</span></div> : null}
                {state?.pending && !run && (
                    <div className="banner info" role="region" aria-label={t("pending.title")}>
                        <Icon name="refresh" size={16}/>
                        <span className="grow"><b>{t("pending.title")}.</b> {t("pending.body", {n: state.pending.steps.length, title: pendingTitle(state.pending.title)})}</span>
                        <button className="sm primary" onClick={() => void resume(true)}>{t("pending.continue")}</button>
                        <button className="sm" onClick={() => void api.DiscardPending().then(() => refresh()).catch((e) => say(errText(e)))}>{t("pending.discard")}</button>
                    </div>
                )}

                <main>
                    {tab === "launcher" ? <LauncherSetup/> : tab === "widgets" ? <Widgets onInstallRainmeter={() => void startProfile(selectionProfile(["rainmeter"], "Rainmeter"))}/> : !state ? <div className="pad"><h2>{t("rail.scanning")}</h2><ScanProgress kind="pc" current={scanStep.pc ?? null}/></div> : tab === "home" ? (
                        <Home apps={state.apps} profiles={state.profiles} featured={state.featured ?? []} upgrades={pending} upgradesBusy={upgradesBusy}
                              health={health} onOpenHealth={() => go("health")} onOpenPopular={() => { setCategory(POPULAR); setTab("catalog"); }}
                              onInstallApp={(a) => void startProfile(selectionProfile([a.id], a.name))} onDetail={setDetail}
                              onInstall={(p) => void startProfile(p)}
                              onOpenProfile={(id) => { setFocusProfile(id); setTab("profiles"); }}
                              onCheckUpgrades={() => void checkUpgrades()} onOpenUpdates={() => go("updates")}
                              onOpenCategory={(top) => { setCategory(top); setTab("catalog"); }}/>
                    ) : tab === "profiles" ? (
                        <Profiles state={state} focus={focusProfile} advanced={advanced} onFocusDone={() => setFocusProfile(null)} onInstall={(p) => void startProfile(p)} onChanged={refresh} say={say}
                                  onImport={() => void importProfile()} onImportCode={() => setCodeDialog(true)} onFromPC={saveFromPC} onEdit={editProfile} onDetail={setDetail}
                                  onKitInstall={(ids) => void startKit(ids)} onAdmin={() => void retryAdmin()} kitTick={kitTick}/>
                    ) : tab === "catalog" ? (
                        <Catalog apps={state.apps} featured={state.featured ?? []} advanced={advanced} selection={selection} setSelection={setSelection} initialCategory={category}
                                 onInstall={() => void startProfile(selectionProfile(selection))}
                                 onInstallOne={(a) => void startProfile(selectionProfile([a.id], a.name))}
                                 onSave={saveSelection} openURL={(u) => safe(api.OpenURL(u))} onDetail={setDetail} slashSearch={settings.keyShortcuts} seed={catalogSeed}/>
                    ) : tab === "health" ? (
                        <Health advanced={advanced} result={health} busy={healthBusy} step={scanStep.health ?? null} updatesBusy={healthUpdBusy} admin={state.admin} byId={byId}
                                onScan={() => void scanHealth()} onUpdates={() => void healthUpdates()} onExport={() => void exportHealth()}
                                onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))} onLink={openLink}
                                onInstallApp={(a) => void startProfile(selectionProfile([a.id], a.name))} onDetail={setDetail}
                                onRepair={(ids) => void startRepair(ids)} onRestart={() => setRestartAsk(true)}/>
                    ) : tab === "storage" ? (
                        <Storage admin={state.admin} say={say} refreshKey={storageTick} onOptimize={(ids) => void startRepair(ids)}
                                 onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))}/>
                    ) : tab === "startup" ? (
                        <Startup admin={state.admin} say={say} onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))}/>
                    ) : tab === "developer" ? (
                        <Developer admin={state.admin} say={say} refreshKey={developerTick} onRun={(ids) => void startRepair(ids)}
                                   onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))}/>
                    ) : tab === "privacy" ? (
                        <Privacy say={say}/>
                    ) : tab === "uninstall" ? (
                        <Uninstall apps={state.apps} admin={state.admin} say={say} refreshKey={uninstallTick} onUninstall={(list) => void startUninstallMany(list)}
                                   onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))}/>
                    ) : tab === "games" ? (
                        <Games apps={state.apps} say={say} onOpen={(u) => safe(api.OpenURL(u))} onDetail={setDetail}
                               onBrowse={() => { setCategory("gaming"); setTab("catalog"); }}/>
                    ) : tab === "backup" ? (
                        <Backup say={say} advanced={advanced} appCount={state.apps.filter((a) => a.installed).length}
                                onInstallProfile={(p, done) => void startProfile(p, done)}/>
                    ) : (
                        <Updates upgrades={upgrades} busy={upgradesBusy} onCheck={() => void checkUpgrades()} onUpdate={(ids) => void startUpgrades(ids)}
                                 onIgnore={(id, c) => void ignoreUpdate(id, c)} onStopIgnoring={(id) => void stopIgnoring(id)} byId={byId} onDetail={setDetail}
                                 historyKey={historyTick} say={say} onRollback={(e, skip) => void startRollback(e, skip)}/>
                    )}
                </main>
            </div>

            {run && <RunModal run={run} advanced={advanced} byId={byId} admin={!!state?.admin} onConfirm={() => void confirmRun()} onCancel={() => safe(api.Cancel())}
                              onClose={closeRun} onAdmin={() => void api.RestartAsAdmin().catch((e) => say(errText(e)))}
                              onScript={() => runner?.profile && api.ExportScript(runner.profile).then((p) => p && say(t("toast.savedTo", {path: p}))).catch((e) => say(errText(e)))}
                              onCopy={() => void copyLog()} onRetry={() => void resume(false)} onRetryAdmin={() => void retryAdmin()}/>}
            {showSettings && <SettingsDialog value={settings} onChange={setSettings} version={state?.version ?? ""}
                                             onLauncher={() => { setShowSettings(false); go("launcher"); }}
                                             onCheck={() => void checkUpdate(true)} onClose={() => setShowSettings(false)}
                                             folder={folder} onChangeFolder={() => void pickFolder()} onResetFolder={() => void resetFolder()}/>}
            {pendingFolder && (
                <ConfirmDialog title={t("folder.title")} body={t("folder.body", {path: pendingFolder})} confirm={t("folder.confirm")}
                               onConfirm={() => void confirmFolder()} onClose={() => setPendingFolder(null)}>
                    <label className="check">
                        <input type="checkbox" checked={copyProfiles} onChange={(e) => setCopyProfiles(e.target.checked)}/>
                        {t("folder.copy", {n: folder?.count ?? 0})}
                    </label>
                </ConfirmDialog>
            )}
            {restartAsk && <ConfirmDialog title={t("health.restartTitle")} body={t("health.restartBody")} confirm={t("health.restartNow")} danger
                                          onConfirm={() => void restartPC()} onClose={() => setRestartAsk(false)}/>}
            {naming && <NameDialog {...naming} onClose={() => setNaming(null)}/>}
            {codeDialog && <CodeDialog title={t("dlg.importCode")} placeholder={t("dlg.codePlaceholder")} ok={t("profiles.import")}
                                       onOk={(c) => void importCode(c)} onClose={() => setCodeDialog(false)}/>}
            {showPalette && <Palette build={buildPalette} onClose={() => setShowPalette(false)}/>}
            {showTour && <Tour onClose={closeTour}/>}
            {shown && <AppDetail advanced={advanced} app={shown} byId={byId} onClose={() => setDetail(null)} openURL={(u) => safe(api.OpenURL(u))}
                                 onInstall={(a) => { setDetail(null); void startProfile(selectionProfile([a.id], a.name)); }}
                                 onUninstall={(a) => { setDetail(null); void startUninstall(a); }}
                                 onCopy={(c) => void copyText(c, t("detail.copied"))}/>}
            {toast && <div className="toast" role="status">{toast}</div>}
        </div>
        </IconsContext.Provider>
    );
}

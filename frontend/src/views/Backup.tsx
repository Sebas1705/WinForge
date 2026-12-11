import {useCallback, useEffect, useState} from "react";
import {api, errText, type BackupPreview, type BackupRequest, type BackupSet, type Coverage} from "../api";
import {Icon, type IconName} from "../components/Icon";
import {Segmented} from "../components/Modals";
import {TaskViewer} from "../components/TaskViewer";
import {t, type Key} from "../lib/i18n";
import {usePageState} from "../lib/pageState";
import {usePageStateLive} from "../lib/pageStateLive";
import {getTasks, runningOf, startTask, tasksOf, useTasks} from "../lib/taskStore";
import type {Profile} from "../lib/model";

const SET_ICON: Record<string, IconName> = {
    vscode: "code2", "vscode-insiders": "code2", vscodium: "code2", cursor: "code2", jetbrains: "code2", sublime: "code2", vim: "code2", androidstudio: "code2", twinkletray: "monitor", everything: "search", rainmeter: "monitor",
    git: "code", githubcli: "code", terminal: "monitor", alacritty: "monitor", wezterm: "monitor", powershell: "monitor", shell: "monitor",
    ssh: "lock", docker: "layers", wsl: "windows", cargo: "wrench", notepadpp: "list", powertoys: "wrench", flowlauncher: "search",
    altsnap: "grid", soundswitch: "play", translucenttb: "monitor", autohotkey: "play", sharex: "monitor", obs: "play", vlc: "play", mpv: "play", winget: "download",
};

const size = (b: number) => (b >= 1 << 30 ? `${(b / (1 << 30)).toFixed(1)} GB` : b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(b / 1024))} KB`);
const flip = (set: Set<string>, id: string) => { const n = new Set(set); if (n.has(id)) n.delete(id); else n.add(id); return n; };
const folderName = (d: string) => d.split(/[\\/]/).filter(Boolean).pop() ?? d;
const holds = (folder: string, file: string) => file.startsWith(folder.replace(/[\\/]+$/, "") + "\\");
const filesText = (n: number) => (n === 1 ? t("backup.file1") : t("backup.files", {n}));
const setName = (id: string) => t(`backup.set.${id}` as Key);
const setHint = (id: string) => t(`backup.set.${id}.hint` as Key);

type Stage = "off" | "wait" | "run" | "ok" | "fail" | "skip";

/** A checklist row: a box, an icon, a title with a line under it, and a note at the end. */
function Row(p: { checked: boolean; onChange: () => void; icon: IconName; title: string; hint?: string; note?: string; disabled?: boolean; label?: string }) {
    return (
        <li>
            <label className={p.disabled ? "off" : ""}>
                <input type="checkbox" checked={p.checked} disabled={p.disabled} onChange={p.onChange} aria-label={p.label ?? p.title}/>
                <span className="bubble sm"><Icon name={p.icon} size={18}/></span>
                <span className="grow"><b>{p.title}</b>{p.hint && <small className="muted">{p.hint}</small>}</span>
                {p.note && <span className="mono muted small">{p.note}</span>}
            </label>
        </li>
    );
}

function Picks(p: { onAll: () => void; onNone: () => void }) {
    return (
        <span className="picks">
            <button type="button" className="linkbtn" onClick={p.onAll}>{t("backup.selectAll")}</button>
            <button type="button" className="linkbtn" onClick={p.onNone}>{t("backup.selectNone")}</button>
        </span>
    );
}

export function Backup(p: {
    say: (m: string) => void; advanced: boolean; appCount: number;
    /** Runs the install flow for a profile; `done` is called when its dialog closes. */
    onInstallProfile: (profile: Profile, done: (o: { ran: boolean; failed: string[] }) => void) => void;
}) {
    const [mode, setMode] = usePageState<"create" | "rebuild">("backup:mode", "create");
    return (
        <div className="page backup">
            <header className="pagehead">
                <div>
                    <h1>{t("backup.title")}</h1>
                    <p className="muted">{t("backup.intro")}</p>
                </div>
                <span className="grow"/>
                <Segmented value={mode} onChange={setMode} options={[["create", t("backup.tab.create")], ["rebuild", t("backup.tab.rebuild")]]}/>
            </header>
            <p className="muted small hint"><Icon name="shield" size={14}/> {t("backup.safe")}</p>
            <TaskViewer kind="backup"/>
            {mode === "create" ? <Create {...p}/> : <Rebuild {...p}/>}
        </div>
    );
}

/**
 * One backup job at a time (creating or rebuilding), kept in the task store so it survives leaving the page.
 * `begin` returns null, with a toast, when one is already running.
 */
function useBackupJob(say: (m: string) => void) {
    const busy = !!runningOf(useTasks("backup"));
    const begin = (title: string, tag: string) => {
        const active = runningOf(tasksOf(getTasks(), "backup"));
        if (active) { say(t("tasks.busy", {task: active.title})); return null; }
        return startTask("backup", title, {tag});
    };
    return {busy, begin};
}

function Create(p: { say: (m: string) => void; advanced: boolean; appCount: number }) {
    // What was picked and how the last backup ended are kept while the app runs, so leaving the page does not lose them.
    const [sets, setSets] = usePageState<BackupSet[] | null>("backup:create:sets", null);
    const [picked, setPicked] = usePageState<Set<string>>("backup:create:picked", () => new Set());
    const [withApps, setWithApps] = usePageState("backup:create:withApps", true);
    const [folders, setFolders] = usePageState<string[]>("backup:create:folders", []);
    const [full, setFull] = usePageState("backup:create:full", true);
    const [repoRoot, setRepoRoot] = usePageState("backup:create:repoRoot", "");
    // What a full copy would hold, with the request it was worked out for: it is only shown while both match.
    const [review, setReview] = usePageStateLive<{ key: string; cov: Coverage; recipePicks: Map<string, boolean> } | null>("backup:create:review", null);
    const [checking, setChecking] = useState(false);
    const [working, setBusy] = useState(false);
    const job = useBackupJob(p.say);
    const busy = working || job.busy;
    const [result, setResult] = usePageStateLive<string | null>("backup:create:result", null);

    const load = useCallback(async () => {
        try {
            const found = await api.BackupSets();
            setSets(found);
            setPicked(new Set(found.map((s) => s.id)));
        } catch (e) { p.say(errText(e)); setSets([]); }
    }, [p.say]);
    useEffect(() => { if (sets === null) void load(); }, [load]);

    const addFolder = async () => {
        try {
            const dir = await api.PickFolder();
            if (dir && !folders.includes(dir)) setFolders([...folders, dir]);
        } catch (e) { p.say(errText(e)); }
    };

    const request = (over: string[] = folders): BackupRequest => ({
        sets: [...picked], apps: (full || withApps) && p.appCount > 0, folders: over, full, repoRoot: full ? repoRoot : "",
    });
    const shown = full && review?.key === JSON.stringify(request()) ? review : null;
    const excludedRecipes = shown ? shown.cov.recipes.filter((name) =>
        !(shown.recipePicks.get(name) ?? !shown.cov.suspects.includes(name)),
    ) : [];
    const pickRecipe = (name: string, checked: boolean) => {
        if (shown) setReview({...shown, recipePicks: new Map(shown.recipePicks).set(name, checked)});
    };

    const pickRepos = async () => {
        try {
            const dir = await api.PickFolder();
            if (dir) setRepoRoot(dir);
        } catch (e) { p.say(errText(e)); }
    };

    const check = async (req: BackupRequest, recipePicks = new Map<string, boolean>()) => {
        setChecking(true);
        setResult(null);
        try {
            setReview({key: JSON.stringify(req), cov: await api.PrepareBackup(req), recipePicks});
        } catch (e) { setReview(null); p.say(errText(e)); } finally { setChecking(false); }
    };

    const leaveOut = (dir: string) => {
        const rest = folders.filter((x) => x !== dir);
        setFolders(rest);
        void check(request(rest), shown?.recipePicks);
    };

    const create = async () => {
        const req = request();
        if (excludedRecipes.length > 0) req.excludeRecipes = excludedRecipes;
        if (!full && req.sets.length === 0 && !req.apps && folders.length === 0) return p.say(t("backup.nothing"));
        const handle = job.begin(t("tasks.backup.create"), "create");
        if (!handle) return;
        setBusy(true);
        setResult(null);
        try {
            const r = await api.CreateBackup(req);
            if (r.path) {
                const verdict = (r.verified ? t("backup.verified") : t("backup.notVerified", {n: r.problems}))
                    + (r.skipped > 0 ? ` ${t("backup.skipped", {n: r.skipped})}` : "");
                const made = t("backup.made", {path: r.path, files: r.files, size: size(r.bytes)});
                setResult(`${made} ${verdict}`);
                p.say(made);
                handle.done(`${made} ${verdict}`);
                setReview(null);
            } else handle.cancelled(); // the save dialog was closed
        } catch (e) { handle.fail(errText(e)); p.say(errText(e)); } finally { setBusy(false); }
    };

    return (
        <>
            <section>
                <h2>{t("backup.create.title")}</h2>
                <ul className="setlist">
                    <Row checked={full} onChange={() => setFull(!full)} icon="monitor" title={t("backup.full")} hint={t("backup.full.hint")}/>
                    <Row checked={(full || withApps) && p.appCount > 0} disabled={full || p.appCount === 0} onChange={() => setWithApps(!withApps)} icon="layers"
                         title={t("backup.apps")} hint={p.appCount === 0 ? t("backup.apps.none") : full ? t("backup.full.apps") : t("backup.apps.hint", {n: p.appCount})}/>
                </ul>
            </section>

            {full && (
                <section>
                    <h2>{t("backup.repos")}</h2>
                    <p className="muted small">{t("backup.repos.hint")}</p>
                    {repoRoot && (
                        <div className="folderrow">
                            <span className="bubble sm"><Icon name="code" size={18}/></span>
                            <span className="grow"><b>{folderName(repoRoot)}</b><small className="muted mono">{repoRoot}</small></span>
                            <button className="icon" aria-label={t("backup.repos.clear")} onClick={() => setRepoRoot("")}><Icon name="x" size={16}/></button>
                        </div>
                    )}
                    <button onClick={() => void pickRepos()}>{t("backup.repos.pick")}</button>
                </section>
            )}

            <section>
                <div className="sectionhead">
                    <h2>{t("backup.settings")}</h2>
                    {sets && sets.length > 0 && <Picks onAll={() => setPicked(new Set(sets.map((s) => s.id)))} onNone={() => setPicked(new Set())}/>}
                </div>
                {sets === null ? <p className="muted">{t("rail.scanning")}</p>
                    : sets.length === 0 ? <p className="muted empty">{t("backup.none")}</p>
                    : (
                        <ul className="setlist">
                            {sets.map((s) => (
                                <Row key={s.id} checked={picked.has(s.id)} onChange={() => setPicked(flip(picked, s.id))} icon={SET_ICON[s.id] ?? "settings"}
                                     title={setName(s.id)} hint={setHint(s.id)} note={filesText(s.files) + (p.advanced && s.bytes > 0 ? ` · ${size(s.bytes)}` : "")}/>
                            ))}
                        </ul>
                    )}
            </section>

            <section>
                <h2>{t("backup.folders")}</h2>
                <p className="muted small">{t("backup.folders.hint")}</p>
                {folders.length > 0 && (
                    <ul className="setlist">
                        {folders.map((d) => (
                            <li key={d}>
                                <div className="folderrow">
                                    <span className="bubble sm"><Icon name="archive" size={18}/></span>
                                    <span className="grow"><b>{folderName(d)}</b><small className="muted mono">{d}</small></span>
                                    <button className="icon" aria-label={t("backup.removeFolder", {name: folderName(d)})} onClick={() => setFolders(folders.filter((x) => x !== d))}>
                                        <Icon name="x" size={16}/>
                                    </button>
                                </div>
                            </li>
                        ))}
                    </ul>
                )}
                <button onClick={() => void addFolder()}><Icon name="plus" size={14}/> {t("backup.addFolder")}</button>
            </section>

            {shown ? (
                <Review cov={shown.cov} folders={folders} busy={busy || checking} onLeaveOut={leaveOut}
                        excludedRecipes={excludedRecipes} onRecipe={pickRecipe} onSave={() => void create()}/>
            ) : (
                <div className="actions">
                    <button className="primary big" disabled={busy || checking} onClick={() => void (full ? check(request()) : create())}>
                        <Icon name="archive" size={16}/> {checking ? t("backup.checking") : t("backup.create")}
                    </button>
                </div>
            )}
            {result && <p className="resultline" role="status">{result}</p>}
        </>
    );
}

/** What a full copy holds and what it does not, before it is saved. */
function Review(p: {
    cov: Coverage; folders: string[]; busy: boolean; onLeaveOut: (dir: string) => void; onSave: () => void;
    excludedRecipes: string[]; onRecipe: (name: string, checked: boolean) => void;
}) {
    const {counts, gaps, onlyHere, recipes} = p.cov;
    const suspects = p.cov.suspects.filter((s) => !recipes.includes(s));
    const suspicious = p.folders.filter((d) => suspects.some((s) => holds(d, s)));
    return (
        <section className="review" aria-labelledby="backup-review">
            <h2 id="backup-review">{t("backup.review")}</h2>
            <p>{t("backup.review.holds", {...counts, recipes: recipes.length - p.excludedRecipes.length})}</p>
            <p className="badge warn"><Icon name="lock" size={14}/> {t("backup.review.plain")}</p>
            {gaps.length > 0 && (
                <>
                    <h3>{t("backup.review.gaps")}</h3>
                    <ul className="plain notes">{gaps.map((g, i) => <li key={i}><b>{g.source}</b>: {g.reason}</li>)}</ul>
                </>
            )}
            {onlyHere.length > 0 && (
                <>
                    <h3>{t("backup.review.onlyHere")}</h3>
                    <p className="muted small">{t("backup.review.onlyHere.hint")}</p>
                    <ul className="plain notes mono">{onlyHere.map((r) => <li key={r.path}>{r.path}</li>)}</ul>
                </>
            )}
            {recipes.length > 0 && (
                <>
                    <h3>{t("backup.review.recipes")}</h3>
                    <ul className="setlist">
                        {recipes.map((name) => {
                            const checked = !p.excludedRecipes.includes(name);
                            return <Row key={name} title={name} icon="code" checked={checked} disabled={p.busy}
                                        hint={p.cov.suspects.includes(name) ? t("backup.review.recipeSuspect") : undefined}
                                        onChange={() => p.onRecipe(name, !checked)}/>;
                        })}
                    </ul>
                </>
            )}
            {suspects.length > 0 && (
                <>
                    <h3>{t("backup.review.suspects")}</h3>
                    <p className="muted small">{t("backup.review.suspects.hint")}</p>
                    <ul className="plain notes mono">{suspects.map((s) => <li key={s}>{s}</li>)}</ul>
                    {suspicious.map((d) => (
                        <button key={d} disabled={p.busy} onClick={() => p.onLeaveOut(d)}>{t("backup.leaveOut", {name: folderName(d)})}</button>
                    ))}
                </>
            )}
            <div className="actions">
                <button className="primary big" disabled={p.busy} onClick={p.onSave}><Icon name="archive" size={16}/> {t("backup.review.save")}</button>
            </div>
        </section>
    );
}

function Rebuild(p: {
    say: (m: string) => void; advanced: boolean;
    onInstallProfile: (profile: Profile, done: (o: { ran: boolean; failed: string[] }) => void) => void;
}) {
    // The chosen backup, its preview, the ticks and the outcome of each stage are kept while the app runs.
    const [prev, setPrev] = usePageState<BackupPreview | null>("backup:rebuild:prev", null);
    const [doApps, setDoApps] = usePageState("backup:rebuild:doApps", false);
    const [pickedSets, setPickedSets] = usePageState<Set<string>>("backup:rebuild:sets", () => new Set());
    const [pickedFolders, setPickedFolders] = usePageState<Set<string>>("backup:rebuild:folders", () => new Set());
    const [dest, setDest] = usePageState("backup:rebuild:dest", "");
    const [working, setBusy] = useState(false);
    const job = useBackupJob(p.say);
    const busy = working || job.busy;
    const [stages, setStages] = usePageStateLive<Record<"apps" | "settings" | "folders", Stage>>("backup:rebuild:stages", {apps: "off", settings: "off", folders: "off"});
    const [notes, setNotes] = usePageStateLive<string[]>("backup:rebuild:notes", []);

    const choose = async () => {
        try {
            const r = await api.PickBackup();
            if (!r) return;
            setPrev(r);
            setDoApps(r.missing > 0);
            setPickedSets(new Set(r.sets.filter((s) => s.new + s.changed > 0 || r.sets.length === 1).map((s) => s.id)));
            setPickedFolders(new Set(r.folders.map((f) => f.name)));
            setDest("");
            setStages({apps: "off", settings: "off", folders: "off"});
            setNotes([]);
        } catch (e) { p.say(errText(e)); }
    };

    const pickDest = async () => {
        try { const d = await api.PickFolder(); if (d) setDest(d); } catch (e) { p.say(errText(e)); }
    };

    const rebuild = async () => {
        if (!prev) return;
        const wantFolders = pickedFolders.size > 0;
        if (wantFolders && !dest) return p.say(t("backup.needDest"));
        const handle = job.begin(t("tasks.backup.rebuild"), "rebuild");
        if (!handle) return;
        setBusy(true);
        setNotes([]);
        const lines: string[] = [];
        const log = (m: string) => { lines.push(m); setNotes((n) => [...n, m]); };
        const stage = (k: "apps" | "settings" | "folders", v: Stage) => {
            setStages((s) => ({...s, [k]: v}));
            if (v === "run") handle.update({live: t(`tasks.backup.stage.${k}` as Key)});
        };
        setStages({apps: doApps ? "wait" : "off", settings: pickedSets.size > 0 ? "wait" : "off", folders: wantFolders ? "wait" : "off"});
        try {
            // 1. Apps first: settings only make sense once the apps are there.
            if (doApps && prev.profile) {
                stage("apps", "run");
                const out = await new Promise<{ ran: boolean; failed: string[] }>((res) => p.onInstallProfile(prev.profile as Profile, res));
                stage("apps", !out.ran ? "skip" : out.failed.length > 0 ? "fail" : "ok");
                log(out.ran ? t("backup.appsDone") : t("backup.appsCancelled"));
            }
            if (pickedSets.size > 0) {
                stage("settings", "run");
                try {
                    const r = await api.RestoreSettings([...pickedSets]);
                    const extra = (r.extensions > 0 ? t("backup.restoredExt", {n: r.extensions}) : "") + (r.backedUp > 0 ? t("backup.restoredKept", {n: r.backedUp}) : "");
                    log(t("backup.setsDone", {n: r.restored, extra}));
                    stage("settings", r.skipped.length > 0 ? "fail" : "ok");
                } catch (e) { stage("settings", "fail"); log(errText(e)); }
            }
            if (wantFolders) {
                stage("folders", "run");
                try {
                    const r = await api.RestoreFolders([...pickedFolders], dest);
                    log(t("backup.foldersDone", {written: r.written, same: r.same, kept: r.kept}));
                    stage("folders", r.skipped.length > 0 ? "fail" : "ok");
                } catch (e) { stage("folders", "fail"); log(errText(e)); }
            }
            p.say(t("backup.rebuilt"));
            handle.done(lines.join(" "));
        } catch (e) {
            handle.fail(errText(e));
            p.say(errText(e));
        } finally { setBusy(false); }
    };

    const stageText = (s: Stage) => (s === "off" ? "" : t(`backup.stage.${s}` as Key));
    const total = pickedFolders.size + pickedSets.size + (doApps ? 1 : 0);

    return (
        <>
            <div className="actions">
                <button className="primary" disabled={busy} onClick={() => void choose()}><Icon name="archive" size={15}/> {t("backup.pick")}</button>
            </div>

            {prev && (
                <>
                    <p className="muted">{prev.host ? t("backup.from", {host: prev.host, date: prev.createdAt, app: prev.app || "?"}) : t("backup.fromUnknown", {date: prev.createdAt})}</p>
                    {prev.intact && prev.checked && <p className="badge ok" role="status"><Icon name="check" size={14}/> {t("backup.intact")}</p>}
                    {prev.intact && !prev.checked && <p className="badge warn" role="status"><Icon name="alert" size={14}/> {t("backup.noSums")}</p>}
                    {!prev.intact && <p className="badge bad" role="alert"><Icon name="alert" size={14}/> {t("backup.damaged", {n: prev.problems.length})}</p>}

                    <section>
                        <h2>{t("backup.stage.apps")} {stages.apps !== "off" && <span className={`stagebadge ${stages.apps}`}>{stageText(stages.apps)}</span>}</h2>
                        {prev.apps.length === 0 ? <p className="muted">{t("backup.stage.apps.none")}</p> : (
                            <ul className="setlist">
                                <Row checked={doApps} disabled={prev.missing === 0} onChange={() => setDoApps(!doApps)} icon="layers"
                                     title={t("backup.apps")} hint={t("backup.stage.apps.body", {missing: prev.missing, have: prev.apps.length - prev.missing})}
                                     note={p.advanced ? prev.apps.filter((a) => !a.installed).map((a) => a.name).join(", ") : undefined}/>
                            </ul>
                        )}
                        {prev.unknown.length > 0 && <p className="muted small">{t("backup.unknownApps", {n: prev.unknown.length})}</p>}
                    </section>

                    <section>
                        <h2>{t("backup.stage.settings")} {stages.settings !== "off" && <span className={`stagebadge ${stages.settings}`}>{stageText(stages.settings)}</span>}</h2>
                        {prev.sets.length === 0 ? <p className="muted">{t("backup.stage.settings.none")}</p> : (
                            <ul className="setlist">
                                {prev.sets.map((s) => (
                                    <Row key={s.id} checked={pickedSets.has(s.id)} onChange={() => setPickedSets(flip(pickedSets, s.id))} icon={SET_ICON[s.id] ?? "settings"}
                                         title={setName(s.id)} hint={setHint(s.id)} note={t("backup.counts", {new: s.new, changed: s.changed, same: s.same})}/>
                                ))}
                            </ul>
                        )}
                        {prev.sets.length > 0 && <p className="muted small">{t("backup.restoreHint")}</p>}
                    </section>

                    <section>
                        <h2>{t("backup.stage.folders")} {stages.folders !== "off" && <span className={`stagebadge ${stages.folders}`}>{stageText(stages.folders)}</span>}</h2>
                        {prev.folders.length === 0 ? <p className="muted">{t("backup.stage.folders.none")}</p> : (
                            <>
                                <ul className="setlist">
                                    {prev.folders.map((f) => (
                                        <Row key={f.dir} checked={pickedFolders.has(f.name)} onChange={() => setPickedFolders(flip(pickedFolders, f.name))} icon="archive"
                                             title={f.name} note={`${filesText(f.files)} · ${size(f.bytes)}`}/>
                                    ))}
                                </ul>
                                <div className="destrow">
                                    <span className="muted">{t("backup.dest")}</span>
                                    <span className="mono grow">{dest || "—"}</span>
                                    <button onClick={() => void pickDest()}>{t("backup.pickDest")}</button>
                                </div>
                            </>
                        )}
                    </section>

                    <div className="actions">
                        <button className="primary big" disabled={busy || total === 0} onClick={() => void rebuild()}>
                            <Icon name="download" size={16}/> {busy ? t("backup.rebuilding") : t("backup.rebuild")}
                        </button>
                    </div>
                    {notes.length > 0 && <ul className="plain notes" role="status">{notes.map((n, i) => <li key={i}>{n}</li>)}</ul>}
                </>
            )}
        </>
    );
}

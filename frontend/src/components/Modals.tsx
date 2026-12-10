import {useEffect, useRef, useState, type ReactNode} from "react";
import {AppIcon} from "./AppIcon";
import {AssistantDialog} from "./AssistantDialog";
import {DiagDialog} from "./DiagDialog";
import {Icon} from "./Icon";
import {Strip} from "./Strip";
import {useModal} from "./useModal";
import {Ring} from "./Visual";
import {t, tOpt, type Key} from "../lib/i18n";
import type {ProfilesFolderInfo} from "../api";
import type {App, Plan, Step, StepStatus} from "../lib/model";
import * as prefs from "../lib/settings";
import {formatElapsed} from "../lib/tally";

export interface RunState {
    title: string;
    plan: Plan;
    status: Record<string, StepStatus>;
    log: string[];
    running: boolean;
    failed: string[] | null;
    /** Why each failed step failed (step key -> reason), from Go's install.Explain. */
    reasons: Record<string, string>;
    /** Latest download percent of each running step. */
    percent: Record<string, number>;
    /** A step finished but Windows has to restart to complete it. */
    reboot: boolean;
    startedAt: number | null;
    /** Whether the plan can be exported as a script (profile plans only). */
    canScript: boolean;
}

export const stepKey = (s: { kind: string; id: string }) => `${s.kind}:${s.id}`;

const ICON: Record<StepStatus, "check" | "x" | "play" | "chevron"> = {pending: "chevron", running: "play", ok: "check", failed: "x", skipped: "chevron"};

export function RunModal(p: {
    run: RunState; admin: boolean; advanced: boolean; byId: Map<string, App>;
    onConfirm: () => void; onCancel: () => void; onClose: () => void; onAdmin: () => void;
    onScript: () => void; onCopy: () => void; onRetry: () => void; onRetryAdmin: () => void;
}) {
    const {run} = p;
    const started = run.running || run.failed !== null;
    const finished = started && !run.running;
    const stateOf = (s: Step): StepStatus => run.status[stepKey(s)] ?? "pending";
    const done = run.plan.steps.filter((s) => ["ok", "failed", "skipped"].includes(stateOf(s))).length;
    const failedCount = run.plan.steps.filter((s) => stateOf(s) === "failed").length;
    const current = run.plan.steps.find((s) => stateOf(s) === "running");
    const logRef = useRef<HTMLPreElement>(null);
    const dialog = useRef<HTMLDivElement>(null);
    const headingRef = useRef<HTMLHeadingElement>(null);
    const [now, setNow] = useState(Date.now());
    const [end, setEnd] = useState<number | null>(null);
    const [showLog, setShowLog] = useState(p.advanced);
    const [stopping, setStopping] = useState(false);

    // Escape closes the dialog only when nothing is running: stopping an
    // installation is a deliberate act with its own button.
    useModal(dialog, run.running ? undefined : p.onClose);

    // The button pressed to start (or Stop, when the run ends) disappears, which would drop focus to the page.
    // The heading is a stable place that also announces the new state.
    useEffect(() => {
        const a = document.activeElement;
        if (!a || a === document.body || !dialog.current?.contains(a)) headingRef.current?.focus({preventScroll: true});
    }, [started, finished]);

    useEffect(() => { logRef.current?.scrollTo?.(0, logRef.current.scrollHeight); }, [run.log, showLog]);
    useEffect(() => {
        if (!run.running) return;
        const id = window.setInterval(() => setNow(Date.now()), 500);
        return () => window.clearInterval(id);
    }, [run.running]);
    useEffect(() => { if (run.failed !== null && end === null) setEnd(Date.now()); }, [run.failed, end]);
    useEffect(() => { if (!run.running) setStopping(false); }, [run.running]);
    // A failed run should show its reason without a click.
    useEffect(() => { if (finished && failedCount > 0) setShowLog(true); }, [finished, failedCount]);

    const cells = run.plan.steps.map((s) => ({on: stateOf(s) === "ok", state: stateOf(s), name: s.name}));
    const heading = !started ? run.title : run.running ? t("run.installing") : failedCount > 0 ? t("run.errors") : t("run.done");
    const elapsed = run.startedAt ? formatElapsed((end ?? now) - run.startedAt) : "";
    const label = (s: Step) =>
        s.kind === "recipe" && (s.id.startsWith("repair-") || s.id.startsWith("optimize-") || s.id.startsWith("feature-")) ? (tOpt(`repair.${s.id}`) ?? s.name)
            : s.kind === "recipe" ? `${t("run.setup")}: ${s.name}`
            : s.kind === "upgrade" ? `${t("run.update")}: ${s.name}`
            : s.kind === "uninstall" ? `${t("run.uninstall")}: ${s.name}`
            : s.kind === "rollback" ? `${t("hist.step")}: ${s.name}` : s.name;
    const reasonOf = (s: Step) => run.reasons[stepKey(s)];
    const needsAdminRetry = !p.admin && run.plan.steps.some((s) => stateOf(s) === "failed" && reasonOf(s) === "admin");
    const stepIcon = (s: Step) => {
        const app = s.kind === "recipe" ? undefined : p.byId.get(s.id);
        return app ? <AppIcon id={app.id} name={app.name} category={app.category} size={26}/>
            : <span className="avatar recipe" style={{width: 26, height: 26}}><Icon name="settings" size={14}/></span>;
    };
    const currentApp = current && current.kind !== "recipe" ? p.byId.get(current.id) : undefined;
    // Spoken once per step, not per tick: the elapsed time and the download percent stay out of it.
    const announce = !started ? ""
        : run.running ? `${current ? t("run.working", {name: current.name}) : t("run.installing")} ${t("run.stepOf", {done, total: cells.length})}`
        : `${heading}. ${t("run.stepOf", {done: done - failedCount, total: cells.length})}${failedCount > 0 ? `, ${t("run.status.failed")}: ${failedCount}` : ""}`;

    return (
        <div className="overlay">
            <div className="modal" ref={dialog} role="dialog" aria-modal="true" aria-label={heading}>
                {started ? (
                    <div className="runhead">
                        <Ring size={92} stroke={9} value={cells.length ? done / cells.length : 0} tone={finished ? (failedCount ? "warn" : "ok") : "accent"} label={t("run.ringLabel", {done, total: cells.length})}>
                            {finished ? <Icon name={failedCount ? "alert" : "check"} size={30}/> : <span className="ringnum">{done}<small>/{cells.length}</small></span>}
                        </Ring>
                        <div className="grow">
                            <h2 tabIndex={-1} ref={headingRef}>{heading}</h2>
                            {current && (
                                <p className="now">
                                    {currentApp ? <AppIcon id={currentApp.id} name={currentApp.name} category={currentApp.category} size={28}/> : null}
                                    <span>{t("run.working", {name: current.name})}</span>
                                </p>
                            )}
                            {finished && <p className="muted">{failedCount > 0 ? t("run.failedHint") : run.reboot ? t("run.rebootNote") : t("run.reboot")}</p>}
                            <Strip cells={cells} size="lg" label={null}/>
                            <span className="mono muted small">{t("run.stepOf", {done, total: cells.length})}{elapsed && ` · ${elapsed}`}</span>
                        </div>
                    </div>
                ) : <h2 tabIndex={-1} ref={headingRef}>{heading}</h2>}
                <p className="sr-only" aria-live="polite" aria-atomic="true">{announce}</p>

                {!started && run.plan.needsAdmin && !p.admin && (
                    <div className="banner warn">
                        <Icon name="lock" size={16}/>
                        <span>{t("run.needsAdmin")}</span>
                        <button onClick={p.onAdmin}>{t("run.restartAdmin")}</button>
                    </div>
                )}

                <ul className="steps">
                    {run.plan.steps.map((s) => {
                        const st = stateOf(s);
                        return (
                            <li key={stepKey(s)} className={st}>
                                {stepIcon(s)}
                                <span className="grow">{label(s)}</span>
                                {s.version && s.kind === "upgrade" && p.advanced && <span className="mono muted">→ {s.version}</span>}
                                {s.admin && <span className="tag"><Icon name="lock" size={11}/></span>}
                                <span className={`stat ${st}`} role="img" aria-label={t(`run.status.${st}` as Key)}><Icon name={ICON[st]} size={15}/></span>
                                {st === "running" && (run.percent[stepKey(s)] ?? 0) > 0 && (
                                    <progress className="dl" value={run.percent[stepKey(s)]} max={100} aria-label={`${s.name}: ${run.percent[stepKey(s)]}%`}/>
                                )}
                                {st === "failed" && reasonOf(s) && <p className="why">{t(`run.reason.${reasonOf(s)}` as Key)}</p>}
                            </li>
                        );
                    })}
                </ul>

                {started && (
                    <>
                        <button className="link toggle" onClick={() => setShowLog(!showLog)} aria-expanded={showLog}>
                            <Icon name="chevron" size={14} className={showLog ? "turn" : ""}/> {t("run.details")}
                        </button>
                        {showLog && <pre ref={logRef} className="log mono">{run.log.join("\n")}</pre>}
                    </>
                )}

                <div className="actions end">
                    {!started && run.canScript && p.advanced && <button className="ghost" onClick={p.onScript}>{t("run.exportScript")}</button>}
                    {started && showLog && <button className="ghost" onClick={p.onCopy}>{t("run.copyLog")}</button>}
                    <span className="grow"/>
                    {!started && <button onClick={p.onClose}>{t("common.cancel")}</button>}
                    {!started && <button className="primary big" onClick={p.onConfirm}><Icon name="download" size={16}/> {run.plan.steps.length === 1 ? t("run.step1") : t("run.steps", {n: run.plan.steps.length})}</button>}
                    {run.running && (
                        <button className="danger" disabled={stopping} onClick={() => { setStopping(true); p.onCancel(); }}>
                            {stopping ? t("run.stopping") : t("run.stop")}
                        </button>
                    )}
                    {finished && failedCount > 0 && needsAdminRetry && <button className="primary" onClick={p.onRetryAdmin}><Icon name="lock" size={15}/> {t("run.retryAdmin")}</button>}
                    {finished && failedCount > 0 && !needsAdminRetry && <button className="primary" onClick={p.onRetry}><Icon name="refresh" size={15}/> {t("run.retryFailed")}</button>}
                    {finished && <button className={failedCount > 0 ? "" : "primary"} onClick={p.onClose}>{t("common.close")}</button>}
                </div>
            </div>
        </div>
    );
}

export function NameDialog(p: { title: string; initial: string; onOk: (n: string) => void; onClose: () => void }) {
    const [v, setV] = useState(p.initial);
    const dialog = useRef<HTMLDivElement>(null);
    useModal(dialog, p.onClose);
    const submit = () => { if (v.trim()) { p.onOk(v.trim()); p.onClose(); } };
    return (
        <div className="overlay" onClick={p.onClose}>
            <div className="modal small" ref={dialog} role="dialog" aria-modal="true" aria-label={p.title} onClick={(e) => e.stopPropagation()}>
                <h2>{p.title}</h2>
                <input data-autofocus value={v} maxLength={60} placeholder={t("dlg.name")} aria-label={t("dlg.name")} onChange={(e) => setV(e.target.value)}
                       onKeyDown={(e) => { if (e.key === "Enter") submit(); }}/>
                <div className="actions end">
                    <button onClick={p.onClose}>{t("common.cancel")}</button>
                    <button className="primary" disabled={!v.trim()} onClick={submit}>{t("dlg.save")}</button>
                </div>
            </div>
        </div>
    );
}

/** A multi-line paste box, for share codes. Enter confirms; Shift+Enter is not needed as codes are one line. */
export function CodeDialog(p: { title: string; placeholder: string; ok: string; onOk: (code: string) => void; onClose: () => void }) {
    const [v, setV] = useState("");
    const dialog = useRef<HTMLDivElement>(null);
    useModal(dialog, p.onClose);
    const submit = () => { if (v.trim()) { p.onOk(v.trim()); p.onClose(); } };
    return (
        <div className="overlay" onClick={p.onClose}>
            <div className="modal small" ref={dialog} role="dialog" aria-modal="true" aria-label={p.title} onClick={(e) => e.stopPropagation()}>
                <h2>{p.title}</h2>
                <textarea data-autofocus className="codebox mono" rows={4} value={v} placeholder={p.placeholder} aria-label={p.title}
                          spellCheck={false} onChange={(e) => setV(e.target.value)}
                          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); submit(); } }}/>
                <div className="actions end">
                    <button onClick={p.onClose}>{t("common.cancel")}</button>
                    <button className="primary" disabled={!v.trim()} onClick={submit}>{p.ok}</button>
                </div>
            </div>
        </div>
    );
}

/** Asks before something that cannot be undone. The safe answer is the focused one. */
export function ConfirmDialog(p: { title: string; body: string; confirm: string; danger?: boolean; children?: ReactNode; onConfirm: () => void; onClose: () => void }) {
    const dialog = useRef<HTMLDivElement>(null);
    useModal(dialog, p.onClose);
    return (
        <div className="overlay" onClick={p.onClose}>
            <div className="modal small" ref={dialog} role="alertdialog" aria-modal="true" aria-label={p.title} onClick={(e) => e.stopPropagation()}>
                <h2>{p.title}</h2>
                <p className="muted">{p.body}</p>
                {p.children}
                <div className="actions end">
                    <button data-autofocus onClick={p.onClose}>{t("common.cancel")}</button>
                    <button className={p.danger ? "danger" : "primary"} onClick={() => { p.onConfirm(); p.onClose(); }}>{p.confirm}</button>
                </div>
            </div>
        </div>
    );
}

export function Segmented<T extends string>(p: { value: T; options: [T, string][]; onChange: (v: T) => void }) {
    return (
        <div className="seg" role="group">
            {p.options.map(([v, label]) => (
                <button key={v} className={p.value === v ? "on" : ""} aria-pressed={p.value === v} onClick={() => p.onChange(v)}>{label}</button>
            ))}
        </div>
    );
}

const STYLE_LABEL = {
    classic: "style.classic", minimal: "style.minimal", material: "style.material",
    liquid: "style.liquid", neumorphic: "style.neumorphic", brutalist: "style.brutalist",
} as const satisfies Record<prefs.DesignStyle, string>;

export function SettingsDialog(p: {
    version: string; value: prefs.Settings; onChange: (s: prefs.Settings) => void; onCheck: () => void; onClose: () => void;
    onLauncher?: () => void;
    /** Where profiles are kept, and the actions to move them; absent while it is not known yet. */
    folder?: ProfilesFolderInfo | null; onChangeFolder?: () => void; onResetFolder?: () => void;
}) {
    const set = (patch: Partial<prefs.Settings>) => p.onChange({...p.value, ...patch});
    const dialog = useRef<HTMLDivElement>(null);
    const [diag, setDiag] = useState(false);
    const [assistant, setAssistant] = useState(false);
    useModal(dialog, p.onClose);
    return (
        <>
        <div className="overlay" onClick={p.onClose}>
            <div className="modal small" ref={dialog} role="dialog" aria-modal="true" aria-label={t("settings.title")} onClick={(e) => e.stopPropagation()}>
                <h2>{t("settings.title")}</h2>
                <div className="field"><span>{t("settings.detail")}</span>
                    <Segmented value={p.value.detail} onChange={(detail) => set({detail})}
                               options={[["simple", t("mode.simple")], ["advanced", t("mode.advanced")]]}/>
                </div>
                <p className="muted small nogap">{t("mode.hint")}</p>
                <div className="field"><span>{t("settings.language")}</span>
                    <Segmented value={p.value.language} onChange={(language) => set({language})}
                               options={[["auto", t("settings.auto")], ["es", "Español"], ["en", "English"]]}/>
                </div>
                <div className="field"><span>{t("settings.theme")}</span>
                    <Segmented value={p.value.theme} onChange={(theme) => set({theme})}
                               options={[["system", t("settings.system")], ["dark", t("settings.dark")], ["light", t("settings.light")]]}/>
                </div>
                <div className="field stacked"><span>{t("settings.style")}</span>
                    <div className="stylegrid" role="group" aria-label={t("settings.style")}>
                        {prefs.STYLES.map((s) => (
                            <button key={s} className={p.value.style === s ? "on" : ""} aria-pressed={p.value.style === s} onClick={() => set({style: s})}>
                                <span className={"sample s-" + s} aria-hidden="true"/>
                                {t(STYLE_LABEL[s])}
                            </button>
                        ))}
                    </div>
                </div>
                <div className="field"><span>{t("settings.accent")}</span>
                    <div className="swatches">
                        {prefs.ACCENTS.map((c) => (
                            <button key={c.value} title={t(`accent.${c.name}` as Key)} aria-label={t(`accent.${c.name}` as Key)} aria-pressed={p.value.accent === c.value}
                                    className={"swatch" + (p.value.accent === c.value ? " on" : "")} style={{background: c.value}}
                                    onClick={() => set({accent: c.value})}/>
                        ))}
                    </div>
                </div>
                <div className="field"><span>{t("settings.density")}</span>
                    <Segmented value={p.value.density} onChange={(density) => set({density})}
                               options={[["comfortable", t("settings.comfortable")], ["compact", t("settings.compact")]]}/>
                </div>
                <div className="field"><span>{t("settings.shortcuts")}</span>
                    <label className="check"><input type="checkbox" checked={p.value.keyShortcuts}
                           onChange={(e) => set({keyShortcuts: e.target.checked})}/> {t("settings.slashSearch")}</label>
                </div>
                {p.onLauncher && <div className="field">
                    <button onClick={p.onLauncher}>{t("hub.settings")}</button>
                </div>}
                {p.folder && (
                    <div className="field stacked folderrow"><span>{t("settings.profilesFolder")}</span>
                        <code className="mono small folderpath" title={p.folder.path}>{p.folder.path}</code>
                        <span className="muted small">{t("settings.profilesFolderCount", {n: p.folder.count})}</span>
                        <div className="actions tight">
                            <button onClick={p.onChangeFolder}>{t("settings.profilesFolderChange")}</button>
                            {p.folder.custom && <button className="ghost" onClick={p.onResetFolder}>{t("settings.profilesFolderDefault")}</button>}
                        </div>
                        <p className="muted small nogap">{t("settings.profilesFolderHint")}</p>
                        {p.folder.problem && <p className="small folderproblem" role="note"><Icon name="alert" size={14}/> {p.folder.problem}</p>}
                    </div>
                )}
                <div className="field"><span>{t("settings.updates")}</span>
                    <label className="check"><input type="checkbox" checked={p.value.checkUpdates}
                           onChange={(e) => set({checkUpdates: e.target.checked})}/> {t("settings.checkAtStart")}</label>
                </div>
                <div className="field"><span className="muted mono">{t("settings.version", {v: p.version})}</span>
                    <button onClick={p.onCheck}>{t("settings.checkNow")}</button>
                </div>
                <div className="field stacked diagfield"><span>{t("diag.section")}</span>
                    <span className="muted small">{t("diag.sectionHint")}</span>
                    <div className="actions tight"><button onClick={() => setDiag(true)}>{t("diag.open")}</button></div>
                </div>
                <div className="field stacked assistfield"><span>{t("assistant.section")}</span>
                    <span className="muted small">{t("assistant.sectionHint")}</span>
                    <div className="actions tight"><button onClick={() => setAssistant(true)}>{t("assistant.open")}</button></div>
                </div>
                <div className="actions end"><button className="primary" onClick={p.onClose}>{t("common.done")}</button></div>
            </div>
        </div>
        {diag && <DiagDialog onClose={() => setDiag(false)}/>}
        {assistant && <AssistantDialog onClose={() => setAssistant(false)}/>}
        </>
    );
}

/** First-run guide: three screens, each one idea, one picture. */
export function Tour(p: { onClose: () => void }) {
    const [i, setI] = useState(0);
    const dialog = useRef<HTMLDivElement>(null);
    useModal(dialog, p.onClose);
    const slides = [
        {icon: "layers" as const, title: t("tour.1.title"), body: t("tour.1.body")},
        {icon: "check" as const, title: t("tour.2.title"), body: t("tour.2.body")},
        {icon: "pulse" as const, title: t("tour.3.title"), body: t("tour.3.body")},
    ];
    const s = slides[i];
    const last = i === slides.length - 1;
    return (
        <div className="overlay">
            <div className="modal tour" ref={dialog} role="dialog" aria-modal="true" aria-label={s.title}>
                <span className="bubble hero"><Icon name={s.icon} size={44}/></span>
                <h2>{s.title}</h2>
                <p>{s.body}</p>
                <div className="dots" aria-hidden>{slides.map((_, n) => <i key={n} className={n === i ? "on" : ""}/>)}</div>
                <div className="actions end">
                    {!last && <button className="ghost" onClick={p.onClose}>{t("tour.skip")}</button>}
                    <button className="primary big" onClick={() => (last ? p.onClose() : setI(i + 1))}>{last ? t("tour.start") : t("tour.next")}</button>
                </div>
            </div>
        </div>
    );
}

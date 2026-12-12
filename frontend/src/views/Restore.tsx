import {useEffect, useState} from "react";
import {api, errText, type RestoreEntry, type RestoreOutcome, type RestoreSummary} from "../api";
import {Icon} from "../components/Icon";
import {t, type Key} from "../lib/i18n";
import {usePageState} from "../lib/pageState";
import {usePageStateLive} from "../lib/pageStateLive";
import type {Profile} from "../lib/model";
import {EntryList} from "./restore/EntryList";
import {DestPicker} from "./restore/DestPicker";

/** Where each step that needs a folder sends it ("settings" restores its folders, "repos" clones into it). */
const DEST_KIND: Record<string, "folders" | "repos"> = {settings: "folders", repos: "repos"};
/** Steps that never apply ticked entries: recipes are approved one by one, the last list runs nothing. */
const NO_APPLY = new Set(["recipes", "manual"]);

type InstallDone = (o: { ran: boolean; failed: string[] }) => void;

/** The restore wizard: ten steps over a verified copy. Progress lives in the Go side, so closing the app keeps it. */
export function Restore(p: { say: (m: string) => void; onInstallProfile: (profile: Profile, done: InstallDone) => void }) {
    const [summary, setSummary] = usePageState<RestoreSummary | null>("restore:summary", null);
    const [idx, setIdx] = usePageState("restore:idx", 0);
    const [entries, setEntries] = usePageStateLive<Record<string, RestoreEntry[]>>("restore:entries", {});
    const [ticks, setTicks] = usePageStateLive<Record<string, string[]>>("restore:ticks", {});
    const [results, setResults] = usePageStateLive<Record<string, RestoreOutcome[]>>("restore:results", {});
    const [dests, setDests] = usePageState<Record<string, string>>("restore:dests", {});
    const [adminFor, setAdminFor] = usePageState<string | null>("restore:admin", null);
    const [problem, setProblem] = usePageStateLive<Record<string, string>>("restore:problem", {});
    const [busy, setBusy] = useState(false);

    const step = summary?.steps[idx]?.id ?? "";
    const list = entries[step];

    const load = async (id: string) => {
        try {
            const got = await api.RestorePreview(id);
            setEntries((e) => ({...e, [id]: got}));
            setTicks((k) => ({...k, [id]: got.filter((x) => x.ticked && !x.done && !x.blocked).map((x) => x.id)}));
            setProblem((m) => { const n = {...m}; delete n[id]; return n; });
        } catch (e) {
            setEntries((m) => ({...m, [id]: []}));
            setProblem((m) => ({...m, [id]: errText(e)}));
        }
    };
    useEffect(() => { if (step && !entries[step]) void load(step); }, [step, entries[step] === undefined]);

    const choose = async () => {
        try {
            const path = await api.PickRestoreCopy();
            if (!path) return;
            const s = await api.RestoreOpen(path);
            setEntries({}); setTicks({}); setResults({}); setDests({}); setProblem({}); setAdminFor(null);
            setSummary(s);
            const first = s.steps.findIndex((x) => x.count > 0 && x.done < x.count);
            setIdx(first < 0 ? 0 : first);
        } catch (e) { p.say(errText(e)); }
    };

    const apply = async (ids: string[]) => {
        if (!step || ids.length === 0 || busy) return;
        setBusy(true);
        try {
            const r = await api.RestoreApply(step, ids);
            if (r.needsAdmin) { setAdminFor(step); return; }
            setAdminFor(null);
            setResults((m) => ({...m, [step]: r.outcomes.filter((o) => o.status !== "pending")}));
            if (r.profile) {
                // Apps and approved recipes are installed through the usual window; its verdict is what gets saved.
                const out = await new Promise<{ ran: boolean; failed: string[] }>((res) => p.onInstallProfile(r.profile as Profile, res));
                if (step === "apps" && out.ran) {
                    for (const id of ids) await api.RestoreRecord(step, id, out.failed.includes(id) ? "failed" : "done", "");
                }
            }
        } catch (e) { p.say(errText(e)); } finally {
            setBusy(false);
            await load(step);
        }
    };

    const pickDest = async (kind: "folders" | "repos") => {
        try {
            const dir = await api.PickFolder();
            if (!dir) return;
            await api.RestoreSetDest(kind, dir);
            setDests((d) => ({...d, [kind]: dir}));
            await load(step);
        } catch (e) { p.say(errText(e)); }
    };

    if (!summary) {
        return (
            <>
                <p className="muted">{t("restore.intro")}</p>
                <div className="actions"><button className="primary" onClick={() => void choose()}><Icon name="archive" size={15}/> {t("restore.pick")}</button></div>
            </>
        );
    }

    const doneOf = (id: string, fallback: number) => entries[id] ? entries[id].filter((e) => e.done).length : fallback;
    const stepText = (id: string, part: "" | ".hint") => t(`restore.step.${id}${part}` as Key);
    const picked = new Set(ticks[step] ?? []);
    const pending = (list ?? []).some((e) => !e.done && !e.blocked);
    const kind = DEST_KIND[step];
    const last = idx >= summary.steps.length - 1;

    return (
        <>
            <div className="actions"><button disabled={busy} onClick={() => void choose()}><Icon name="archive" size={15}/> {t("restore.pick")}</button></div>
            <p className="muted">{summary.host ? t("restore.from", {host: summary.host, date: summary.createdAt, app: summary.app || "?"}) : t("restore.fromUnknown", {date: summary.createdAt})}</p>
            {summary.verified && <p className="badge ok" role="status"><Icon name="check" size={14}/> {t("restore.verified")}</p>}

            <div className="restore">
                <nav className="rail" aria-label={t("restore.rail")}>
                    <ol>
                        {summary.steps.map((s, i) => (
                            <li key={s.id}>
                                <button className={i === idx ? "on" : ""} aria-current={i === idx ? "step" : undefined} disabled={busy} onClick={() => setIdx(i)}>
                                    <span className="num">{i + 1}</span>
                                    <span className="grow">{stepText(s.id, "")}</span>
                                    <span className="mono muted small">{t("restore.railCount", {done: doneOf(s.id, s.done), count: entries[s.id]?.length ?? s.count})}</span>
                                </button>
                            </li>
                        ))}
                    </ol>
                </nav>

                <section className="panel" aria-label={stepText(step, "")}>
                    <h2>{idx + 1} · {stepText(step, "")}</h2>
                    <p className="muted">{stepText(step, ".hint")}</p>
                    {kind && <DestPicker label={t(`restore.dest.${kind}` as Key)} value={dests[kind] ?? ""} disabled={busy} onPick={() => void pickDest(kind)}/>}
                    {adminFor === step && (
                        <div className="badge warn" role="alert">
                            <Icon name="shield" size={14}/> <span className="grow">{t("restore.admin.hint")}</span>
                            <button onClick={() => void api.RestartAsAdmin().catch((e) => p.say(errText(e)))}>{t("restore.admin")}</button>
                        </div>
                    )}
                    {problem[step] ? <p className="badge bad" role="alert"><Icon name="alert" size={14}/> {t("restore.noPreview", {error: problem[step]})}</p>
                        : !list ? <p className="muted">{t("restore.loading")}</p>
                        : list.length === 0 ? <p className="muted">{t("restore.empty")}</p>
                        : <EntryList step={step} entries={list} picked={picked} busy={busy} results={results[step] ?? []}
                                     onToggle={(id) => setTicks((k) => {
                                         const cur = new Set(k[step] ?? []);
                                         if (cur.has(id)) cur.delete(id); else cur.add(id);
                                         return {...k, [step]: [...cur]};
                                     })}
                                     onApprove={(id) => void apply([id])} onRetry={(id) => void apply([id])}/>}

                    <div className="actions foot">
                        <button disabled={busy || idx === 0} onClick={() => setIdx(idx - 1)}>{t("restore.back")}</button>
                        <span className="grow"/>
                        {!NO_APPLY.has(step) && (
                            <button className="primary" disabled={busy || picked.size === 0} onClick={() => void apply([...picked])}>
                                <Icon name="download" size={15}/> {busy ? t("restore.applying") : t("restore.apply")}
                            </button>
                        )}
                        <button disabled={busy || last} onClick={() => setIdx(idx + 1)}>{pending && !NO_APPLY.has(step) ? t("restore.skip") : t("restore.next")}</button>
                    </div>
                    {last && <p className="muted small">{t("restore.last")}</p>}
                </section>
            </div>
        </>
    );
}

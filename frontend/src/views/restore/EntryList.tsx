import {useState} from "react";
import type {RestoreEntry, RestoreOutcome} from "../../api";
import {t, type Key} from "../../lib/i18n";

/**
 * The entries of one step. Done ones are ticked and locked, blocked ones say why, and the ones that run code say so.
 * Text from the copy (titles, scripts) is always rendered as text, never as markup.
 */
export function EntryList(p: {
    step: string; entries: RestoreEntry[]; picked: Set<string>; busy: boolean; results: RestoreOutcome[];
    onToggle: (id: string) => void; onApprove: (id: string) => void; onRetry: (id: string) => void;
}) {
    const [open, setOpen] = useState<string | null>(null);
    const failed = new Map(p.results.filter((o) => o.status === "failed").map((o) => [o.id, o.detail ?? ""]));
    const review = p.step === "recipes";
    const plain = p.step === "manual";
    return (
        <ul className="setlist restorelist">
            {p.entries.map((e) => {
                // A preference travels as its id; its name is one of ours.
                const title = p.step === "preferences" ? t(`restore.pref.${e.id}` as Key) : e.title;
                return (
                    <li key={e.id}>
                        <div className={`entry ${e.done || e.blocked ? "off" : ""}`}>
                            {!review && !plain && (
                                <input type="checkbox" checked={e.done || p.picked.has(e.id)} disabled={e.done || !!e.blocked || p.busy}
                                       onChange={() => p.onToggle(e.id)} aria-label={title}/>
                            )}
                            <span className="grow">
                                <b>{title}</b>
                                {e.risk === "code" && <span className="stagebadge fail">{t("restore.badge.code")}</span>}
                                {e.risk === "admin" && <span className="stagebadge">{t("restore.badge.admin")}</span>}
                                {e.done && <span className="stagebadge ok">{t("restore.done")}</span>}
                                {e.detail && <small className="muted">{e.detail}</small>}
                                {e.blocked && <small className="muted" role="note">{e.blocked}</small>}
                                {e.previous && <small className="muted mono">{t("restore.was", {value: e.previous})}</small>}
                                {failed.has(e.id) && <small className="bad" role="alert">{t("restore.failed", {detail: failed.get(e.id) ?? ""})}</small>}
                            </span>
                            {failed.has(e.id) && <button disabled={p.busy} onClick={() => p.onRetry(e.id)}>{t("restore.retry")}</button>}
                            {review && e.body !== undefined && !e.done && !e.blocked && (
                                <button disabled={p.busy} aria-expanded={open === e.id} onClick={() => setOpen(open === e.id ? null : e.id)}>
                                    {open === e.id ? t("restore.hideScript") : t("restore.review")}
                                </button>
                            )}
                        </div>
                        {review && open === e.id && !e.done && !e.blocked && (
                            <div className="script">
                                <pre tabIndex={0} aria-label={title}>{e.body}</pre>
                                <p className="muted small">{t("restore.approveHint")}</p>
                                <button className="primary" disabled={p.busy} onClick={() => p.onApprove(e.id)}>{t("restore.approve")}</button>
                            </div>
                        )}
                    </li>
                );
            })}
        </ul>
    );
}

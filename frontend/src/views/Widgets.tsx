import {useEffect, useRef, useState, type ChangeEvent} from "react";
import {api} from "../api";
import {resolveLang, t} from "../lib/i18n";
import * as prefs from "../lib/settings";
import {cardIds, monitorSections, type CardId, type WidgetCard, type WidgetsImport, type WidgetsState} from "../lib/widgets";
import "../hub.css";

const scales = [0.8, 1, 1.2, 1.5, 2];

export function Widgets({onInstallRainmeter}: {onInstallRainmeter: () => void}) {
    const [state, setState] = useState<WidgetsState | null>(null);
    const [draft, setDraft] = useState<Record<string, WidgetCard>>({});
    const [preview, setPreview] = useState<WidgetsImport | null>(null);
    const [busy, setBusy] = useState(false);
    const [message, setMessage] = useState("");
    const [error, setError] = useState("");

    // The summary is below the fold: focusing its button brings it into view.
    const applyImport = useRef<HTMLButtonElement>(null);
    useEffect(() => { if (preview && !busy) applyImport.current?.focus(); }, [preview, busy]);

    async function reload() {
        const next = await api.WidgetsState();
        setState(next);
        setDraft(next.config.cards);
    }

    async function run(action: () => Promise<string | void>) {
        setBusy(true);
        setError("");
        setMessage("");
        try {
            const done = await action();
            if (done) setMessage(done);
        } catch (e) {
            setError(String(e instanceof Error ? e.message : e));
        } finally {
            setBusy(false);
        }
    }

    useEffect(() => { void run(reload); }, []); // eslint-disable-line react-hooks/exhaustive-deps

    const change = (id: CardId, part: Partial<WidgetCard>) =>
        setDraft((cards) => ({...cards, [id]: {...cards[id], ...part}}));

    // A field remounts when the saved value changes, so it shows what was stored.
    const saved = (id: CardId, key: "x" | "y" | "warnAt" | "criticalAt" | "include" | "exclude") =>
        `${id}-${key}-${String(state?.config.cards[id]?.[key])}`;

    // Number fields keep what is being typed ("-", an empty box) and report only whole numbers.
    const numberField = (id: CardId, key: "x" | "y" | "warnAt" | "criticalAt", part: Partial<WidgetCard> = {}) => ({
        type: "number" as const,
        defaultValue: draft[id][key],
        onChange: (e: ChangeEvent<HTMLInputElement>) => {
            if (e.target.value !== "") change(id, {...part, [key]: Math.round(Number(e.target.value))});
        },
    });

    // A comma or space separated list, kept as typed and reported as names.
    const listField = (id: CardId, key: "include" | "exclude") => ({
        type: "text" as const,
        defaultValue: (draft[id][key] ?? []).join(", "),
        onChange: (e: ChangeEvent<HTMLInputElement>) => change(id, {[key]: e.target.value.split(/[\s,]+/).filter(Boolean)}),
    });
    const check = (checked: boolean, label: string, onChange: (on: boolean) => void) => (
        <label key={label} className="hub-setup-actions">
            <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)}/>
            {label}
        </label>
    );

    const save = () => run(async () => {
        if (!state) return;
        const language = resolveLang(prefs.load().language, navigator.language);
        await api.WidgetsSave({...state.config, language, cards: draft});
        await reload();
        return t("widgets.saved");
    });

    return (
        <section className="pad hub-setup widgets" aria-labelledby="widgets-title">
            <h2 id="widgets-title">{t("widgets.title")}</h2>
            <p className="muted">{t("widgets.intro")}</p>
            {state && !state.installed && <div className="hub-setup-actions">
                <p>{t("widgets.noRainmeter")}</p>
                <button type="button" onClick={onInstallRainmeter}>{t("widgets.install")}</button>
                <button type="button" onClick={() => void run(reload)}>{t("widgets.recheck")}</button>
            </div>}
            {state && state.otherSkins.length > 0 &&
                <p role="note">{t("widgets.otherSkins", {skins: state.otherSkins.join(", ")})}</p>}
            {error && <p role="alert">{error}</p>}
            <p role="status">{busy ? t("hub.working") : message}</p>

            {state && cardIds.map((id) => {
                const card = draft[id];
                if (!card) return null;
                const name = t(`widgets.${id}`);
                return (
                    <fieldset key={id} disabled={busy} className="widgets-card">
                        <legend>{name}</legend>
                        <div className="hub-setup-actions">
                            <label className="hub-setup-actions">
                                <input type="checkbox" checked={card.on} onChange={(e) => change(id, {on: e.target.checked})}/>
                                {t("widgets.show", {card: name})}
                            </label>
                            <label>{t("widgets.scale")}{" "}
                                <select value={card.scale} onChange={(e) => change(id, {scale: Number(e.target.value)})}>
                                    {[...new Set([...scales, card.scale])].sort().map((s) =>
                                        <option key={s} value={s}>{Math.round(s * 100)}%</option>)}
                                </select>
                            </label>
                            {id !== "monitor" && <label>{t("widgets.rows")}{" "}
                                <select value={card.rows} onChange={(e) => change(id, {rows: Number(e.target.value)})}>
                                    {Array.from({length: 12}, (_, i) => i + 1).map((n) => <option key={n} value={n}>{n}</option>)}
                                </select>
                            </label>}
                            <label>{t("widgets.colour")}{" "}
                                <input type="color" value={card.accent} onChange={(e) => change(id, {accent: e.target.value})}/>
                            </label>
                            <label>{t("widgets.cardTitle")}{" "}
                                <input type="text" maxLength={30} value={card.title} placeholder={name}
                                       onChange={(e) => change(id, {title: e.target.value})}/>
                            </label>
                        </div>
                        <div className="hub-setup-actions">
                            <label>{t("widgets.x")}{" "}
                                <input key={saved(id, "x")} {...numberField(id, "x", {placed: true})}/>
                            </label>
                            <label>{t("widgets.y")}{" "}
                                <input key={saved(id, "y")} {...numberField(id, "y", {placed: true})}/>
                            </label>
                        </div>
                        {id === "disks" && <>
                            <fieldset>
                                <legend>{t("widgets.drives")}</legend>
                                <div className="hub-setup-actions">
                                    {[...new Set([...state.drives, ...card.drives])].map((drive) => (
                                        <label key={drive} className="hub-setup-actions">
                                            <input type="checkbox" checked={card.drives.length === 0 || card.drives.includes(drive)}
                                                   onChange={(e) => {
                                                       const chosen = card.drives.length ? card.drives : state.drives;
                                                       const next = e.target.checked
                                                           ? [...chosen, drive] : chosen.filter((d) => d !== drive);
                                                       if (next.length) change(id, {drives: next});
                                                   }}/>
                                            {drive}
                                        </label>
                                    ))}
                                </div>
                            </fieldset>
                            <div className="hub-setup-actions">
                                <label>{t("widgets.warnAt")}{" "}
                                    <input key={saved(id, "warnAt")} {...numberField(id, "warnAt")} min={1} max={100}/>
                                </label>
                                <label>{t("widgets.criticalAt")}{" "}
                                    <input key={saved(id, "criticalAt")} {...numberField(id, "criticalAt")} min={1} max={100}/>
                                </label>
                            </div>
                        </>}
                        {(id === "github" || id === "reviews") && <div className="hub-setup-actions">
                            <label>{t("widgets.include")}{" "}<input key={saved(id, "include")} {...listField(id, "include")}/></label>
                            <label>{t("widgets.exclude")}{" "}<input key={saved(id, "exclude")} {...listField(id, "exclude")}/></label>
                        </div>}
                        {id === "runners" && <div className="hub-setup-actions">
                            <label>{t("widgets.filter")}{" "}
                                <input type="text" maxLength={64} value={card.filter} onChange={(e) => change(id, {filter: e.target.value})}/>
                            </label>
                        </div>}
                        {id === "docker" && <div className="hub-setup-actions">
                            {check(!card.hideUsage, t("widgets.usage"), (on) => change(id, {hideUsage: !on}))}
                        </div>}
                        {(id === "docker" || id === "runners") && <>
                            <div className="hub-setup-actions">
                                <label>{t("widgets.click")}{" "}
                                    <select value={card.click} aria-describedby={`widgets-confirm-stop-${id}`}
                                            onChange={(e) => change(id, {click: e.target.value as WidgetCard["click"]})}>
                                        <option value="open">{t("widgets.clickOpen")}</option>
                                        <option value="stop">{t("widgets.clickStop")}</option>
                                        <option value="restart">{t("widgets.clickRestart")}</option>
                                    </select>
                                </label>
                                {check(card.autoRestart, t("widgets.autoRestart"), (on) => change(id, {autoRestart: on}))}
                            </div>
                            <p id={`widgets-confirm-stop-${id}`} className="muted">{t("widgets.confirmStop")}</p>
                        </>}
                        {id === "ai" && <div className="hub-setup-actions">
                            {check(!card.hideOllama, "Ollama", (on) => change(id, {hideOllama: !on}))}
                            {check(!card.hideClaude, t("widgets.claude"), (on) => change(id, {hideClaude: !on}))}
                        </div>}
                        {id === "monitor" && <>
                            <div className="hub-setup-actions">
                                {monitorSections.map((section) => {
                                    const hidden = card.hidden ?? [];
                                    return check(!hidden.includes(section), t(`widgets.section.${section}`), (on) =>
                                        change(id, {hidden: on ? hidden.filter((h) => h !== section) : [...hidden, section]}));
                                })}
                            </div>
                            <p className="muted">{t("widgets.monitorNote")}</p>
                        </>}
                        {id === "projects" && <>
                            <ul>
                                {card.folders.map((folder) => <li key={folder} className="hub-setup-actions">
                                    <span>{folder}</span>
                                    <button type="button" aria-label={t("widgets.removeFolder", {folder})}
                                            onClick={() => change(id, {folders: card.folders.filter((f) => f !== folder)})}>
                                        {t("widgets.remove")}
                                    </button>
                                </li>)}
                            </ul>
                            <div className="hub-setup-actions">
                                <button type="button" onClick={() => void run(async () => {
                                    const folder = await api.PickFolder();
                                    if (folder && !card.folders.includes(folder)) change(id, {folders: [...card.folders, folder]});
                                })}>{t("widgets.addFolder")}</button>
                                <label className="hub-setup-actions">
                                    <input type="checkbox" checked={card.onlyChanged}
                                           onChange={(e) => change(id, {onlyChanged: e.target.checked})}/>
                                    {t("widgets.onlyChanged")}
                                </label>
                            </div>
                        </>}
                    </fieldset>
                );
            })}

            {state && <div className="hub-setup-actions">
                <button type="button" className="primary" disabled={busy} onClick={() => void save()}>{t("widgets.save")}</button>
                <button type="button" disabled={busy || !state.installed} onClick={() => void run(async () => {
                    await api.WidgetsKeepPositions();
                    // Only the positions are taken: the rest of what is being edited stays.
                    const next = await api.WidgetsState();
                    setState(next);
                    setDraft((cards) => Object.fromEntries(Object.entries(cards).map(([id, card]) => {
                        const kept = next.config.cards[id];
                        return [id, kept ? {...card, x: kept.x, y: kept.y, placed: kept.placed} : card];
                    })));
                    return t("widgets.kept");
                })}>{t("widgets.keepPositions")}</button>
                <button type="button" disabled={busy} onClick={() => void run(async () => {
                    if (await api.WidgetsExport()) return t("widgets.exported");
                })}>{t("widgets.export")}</button>
                <button type="button" disabled={busy} onClick={() => void run(async () => {
                    const next = await api.WidgetsPreviewImport();
                    setPreview(next.file ? next : null);
                })}>{t("widgets.import")}</button>
            </div>}
            <p className="muted">{t("widgets.note")}</p>

            {preview && <fieldset disabled={busy} className="widgets-card">
                <legend>{t("widgets.importTitle")}</legend>
                <p>{preview.file}</p>
                <p>{t("widgets.importCards", {cards: preview.cards.map((c) => t(`widgets.${c as CardId}`)).join(", ") || "—"})}</p>
                {(preview.folders?.length ?? 0) > 0 && <p>{t("widgets.importFolders", {items: preview.folders!.join(", ")})}</p>}
                {preview.missing.length > 0 && <p>{t("widgets.importMissing", {items: preview.missing.join(", ")})}</p>}
                <div className="hub-setup-actions">
                    <button ref={applyImport} type="button" className="primary" onClick={() => void run(async () => {
                        await api.WidgetsImport();
                        setPreview(null);
                        await reload();
                        return t("widgets.imported");
                    })}>{t("widgets.importApply")}</button>
                    <button type="button" onClick={() => setPreview(null)}>{t("common.cancel")}</button>
                </div>
            </fieldset>}
        </section>
    );
}

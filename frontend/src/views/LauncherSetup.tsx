import {useEffect, useState} from "react";
import {api, errText} from "../api";
import {defaultLayout, type HubApp, type HubEditView, type HubEntry, type HubLayout, type HubSettings, type HubSize} from "../lib/hub";
import {t, tOpt} from "../lib/i18n";

const emptyEntry: HubEntry = {name: "", group: "", hidden: false};

async function loadInventory() {
    const [view, available] = await Promise.all([api.HubEditView(), api.HubImportAvailable()]);
    return {view, available};
}

export function LauncherSetup() {
    const [settings, setSettings] = useState<HubSettings>();
    const [hotkey, setHotkey] = useState("");
    const [inventory, setInventory] = useState<{view: HubEditView; available: boolean}>();
    const [entries, setEntries] = useState<Record<string, HubEntry>>({});
    const [order, setOrder] = useState<string[]>();
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState("");
    const [saved, setSaved] = useState(false);

    useEffect(() => {
        let active = true;
        const fail = (e: unknown) => { if (active) setError(errText(e)); };
        void api.HubSettings().then((current) => {
            if (active) {
                setSettings(current);
                setHotkey(current.hotkey);
            }
        }).catch(fail);
        void api.HubRefresh().catch(fail).then(loadInventory).then((next) => {
            if (active) setInventory(next);
        }).catch(fail);
        return () => { active = false; };
    }, []);

    const view = inventory?.view;
    const groups = order ?? view?.groups.map((group) => group.name) ?? [];
    const dirty = Boolean(order || Object.keys(entries).length);
    const configBlocked = !settings || settings.problem === "config-unavailable";
    const layout = settings?.layout ?? defaultLayout;
    const sizes: HubSize[] = ["small", "medium", "large"];

    function setLayout(change: Partial<HubLayout>) {
        void run(async () => {
            await api.HubSetLayout({...layout, ...change});
            setSettings(await api.HubSettings());
        });
    }
    const labelGroup = (group: string) => group || t("hub.other");

    async function run(action: () => Promise<void>) {
        setBusy(true);
        setError("");
        setSaved(false);
        try {
            await action();
        } catch (e) {
            setError(errText(e));
        } finally {
            setBusy(false);
        }
    }

    function moveGroup(index: number, step: number) {
        const next = [...groups];
        [next[index], next[index + step]] = [next[index + step], next[index]];
        setOrder(next);
        setSaved(false);
    }

    function edit(app: HubApp, change: Partial<HubEntry>) {
        setEntries((previous) => ({
            ...previous,
            [app.id]: {...(previous[app.id] ?? view?.entries[app.id] ?? emptyEntry), ...change},
        }));
        setSaved(false);
    }

    function row(app: HubApp, group = "") {
        const entry = entries[app.id] ?? view?.entries[app.id] ?? emptyEntry;
        return <li key={app.id} className="hub-setup-entry">
            <strong>{app.name}</strong>
            <label>{t("hub.name")}
                <input aria-label={t("hub.nameFor", {app: app.name})} value={entry.name} placeholder={app.name}
                       onChange={(event) => edit(app, {name: event.target.value})}/>
            </label>
            <label>{t("hub.group")}
                <input aria-label={t("hub.groupFor", {app: app.name})} value={entry.group} placeholder={group}
                       list="hub-setup-groups" onChange={(event) => edit(app, {group: event.target.value})}/>
            </label>
            <label className="hub-setup-actions">
                <input type="checkbox" aria-label={t("hub.hideApp", {app: app.name})} checked={entry.hidden}
                       onChange={(event) => edit(app, {hidden: event.target.checked})}/>
                {t("hub.hidden")}
            </label>
        </li>;
    }

    return <section className="page hub-setup" aria-labelledby="hub-setup-title">
        <a className="hub-skip" href="#hub-setup-entries">{t("hub.skip")}</a>
        <header className="pagehead"><h1 id="hub-setup-title">{t("hub.nav")}</h1></header>
        <form onSubmit={(event) => {
            event.preventDefault();
            if (configBlocked || busy || !hotkey.trim() || hotkey.trim() === settings?.hotkey) return;
            void run(async () => {
                await api.HubSetHotkey(hotkey);
                const next = await api.HubSettings();
                setSettings(next);
                setHotkey(next.hotkey);
            });
        }}>
            <fieldset disabled={busy || configBlocked}>
                <legend>{t("hub.settings")}</legend>
                <label className="hub-setup-actions">
                    <input type="checkbox" checked={settings?.enabled ?? false} onChange={(event) => {
                        const enabled = event.target.checked;
                        void run(async () => {
                            await api.HubSetEnabled(enabled);
                            setSettings(await api.HubSettings());
                        });
                    }}/>
                    {t("hub.enabled")}
                </label>
                <div className="hub-setup-actions">
                    <label htmlFor="hub-setup-hotkey">{t("hub.hotkey")}</label>
                    <input id="hub-setup-hotkey" value={hotkey} aria-describedby="hub-setup-hotkey-note"
                           onChange={(event) => setHotkey(event.target.value)} />
                    <button disabled={!hotkey.trim() || hotkey.trim() === settings?.hotkey}>{t("common.save")}</button>
                </div>
                <p id="hub-setup-hotkey-note" className="muted">{t("hub.hotkeyNote")}</p>
            </fieldset>
        </form>
        <fieldset className="hub-setup-window" disabled={busy || configBlocked}>
            <legend>{t("hub.window")}</legend>
            <div className="hub-setup-actions">
                <label>{t("hub.windowSize")}{" "}
                    <select value={layout.window} onChange={(event) => setLayout({window: event.target.value as HubSize})}>
                        {sizes.map((size) => <option key={size} value={size}>{t(`hub.window-${size}`)}</option>)}
                    </select>
                </label>
                <label>{t("hub.iconSize")}{" "}
                    <select value={layout.icons} onChange={(event) => setLayout({icons: event.target.value as HubSize})}>
                        {sizes.map((size) => <option key={size} value={size}>{t(`hub.icons-${size}`)}</option>)}
                    </select>
                </label>
                <label>{t("hub.columns")}{" "}
                    <select value={layout.columns} onChange={(event) => setLayout({columns: Number(event.target.value)})}>
                        <option value={0}>{t("hub.columnsAuto")}</option>
                        {[3, 4, 5, 6, 7, 8, 9, 10].map((n) => <option key={n} value={n}>{n}</option>)}
                    </select>
                </label>
                <label className="hub-setup-actions">
                    <input type="checkbox" checked={!layout.hideNames}
                           onChange={(event) => setLayout({hideNames: !event.target.checked})}/>
                    {t("hub.showNames")}
                </label>
                <label className="hub-setup-actions">
                    <input type="checkbox" checked={!layout.hideFooter}
                           onChange={(event) => setLayout({hideFooter: !event.target.checked})}/>
                    {t("hub.showFooter")}
                </label>
            </div>
            <p className="muted">{t("hub.windowNote")}</p>
        </fieldset>
        {settings?.problem && <p role="status">{tOpt(`hub.${settings.problem}`)}</p>}
        {error && <p role="alert">{tOpt(`hub.input-${error}`) ?? tOpt(`hub.${error}`) ?? error}</p>}
        <p role="status" className={saved || busy || !view ? undefined : "sr-only"}>
            {saved ? t("hub.saved") : busy ? t("hub.working") : !view && !error ? t("hub.loading") : ""}
        </p>
        <h2 id="hub-setup-entries" tabIndex={-1}>{t("hub.results")}</h2>
        {view?.problem && <p role="alert">{view.problem}</p>}
        {view && <fieldset disabled={busy || Boolean(view.problem)}>
            <legend>{t("hub.editEntries")}</legend>
            <div className="hub-setup-actions">
                <button className="primary" type="button" disabled={!dirty} onClick={() => void run(async () => {
                    await api.HubSave(entries, groups);
                    setInventory(await loadInventory());
                    setEntries({});
                    setOrder(undefined);
                    setSaved(true);
                })}>{t("hub.saveEntries")}</button>
                {inventory?.available && <button type="button" disabled={dirty} onClick={() => void run(async () => {
                    await api.HubImport();
                    setInventory(await loadInventory());
                })}>{t("hub.import")}</button>}
            </div>
            {groups.length > 0 && <>
                <h3>{t("hub.groupOrder")}</h3>
                <ol className="hub-setup-order">
                    {groups.map((group, index) => <li key={group} className="hub-setup-actions">
                        <span>{labelGroup(group)}</span>
                        <button type="button" aria-label={t("hub.moveUp", {group: labelGroup(group)})}
                                disabled={index === 0} onClick={() => moveGroup(index, -1)}>↑</button>
                        <button type="button" aria-label={t("hub.moveDown", {group: labelGroup(group)})}
                                disabled={index === groups.length - 1} onClick={() => moveGroup(index, 1)}>↓</button>
                    </li>)}
                </ol>
            </>}
            <datalist id="hub-setup-groups">
                {groups.filter(Boolean).map((group) => <option key={group} value={group}/>)}
            </datalist>
            {view.uncatalogued.length > 0 && <>
                <h3>{t("hub.toCatalog", {count: view.uncatalogued.length})}</h3>
                <ul>{view.uncatalogued.map((app) => row(app))}</ul>
            </>}
            {view.groups.map(({name, apps}) => apps.length > 0 && <div key={name}>
                <h3>{labelGroup(name)}</h3>
                <ul>{apps.map((app) => row(app, name))}</ul>
            </div>)}
            {!view.uncatalogued.length && !view.groups.some((group) => group.apps.length) && <p>{t("hub.empty")}</p>}
        </fieldset>}
    </section>;
}

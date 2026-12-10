import {useCallback, useEffect, useRef, useState, type CSSProperties, type KeyboardEvent} from "react";
import {api, on} from "../../api";
import {AppIcon} from "../../components/AppIcon";
import {defaultLayout, gridColumns, iconPixels, visibleApps, type HubApp, type HubView} from "../../lib/hub";
import {resolveLang, setLang, t, tOpt} from "../../lib/i18n";
import {IconsContext, loadIcons, type IconIndex} from "../../lib/icons";
import * as prefs from "../../lib/settings";
import "../../hub.css";

const emptyView: HubView = {groups: [], uncatalogued: []};

function HubAppIcon({app, size}: {app: HubApp; size: number}) {
    const [url, setUrl] = useState("");
    useEffect(() => {
        let mounted = true;
        void api.HubIcon(app.id).then((icon) => { if (mounted) setUrl(icon); }).catch(() => {});
        return () => { mounted = false; };
    }, [app.id]);

    return url
        ? <span className="appicon hub-app-icon" aria-hidden><img src={url} alt="" decoding="async" onError={() => setUrl("")}/></span>
        : <AppIcon id={app.catalogId} name={app.name} category="hub" size={size}/>;
}

export default function Launcher() {
    const [settings, setSettings] = useState(prefs.DEFAULTS);
    const [view, setView] = useState<HubView | null>(null);
    const [layout, setLayout] = useState(defaultLayout);
    const [group, setGroup] = useState(0);
    const [query, setQuery] = useState("");
    const [problem, setProblem] = useState("");
    const [error, setError] = useState(false);
    const [canImport, setCanImport] = useState(false);
    const [busy, setBusy] = useState(false);
    const [icons, setIcons] = useState<IconIndex>({});
    const search = useRef<HTMLInputElement>(null);
    const request = useRef(0);
    const opening = useRef(false);
    const lang = resolveLang(settings.language, navigator.language);
    setLang(lang);

    useEffect(() => { document.documentElement.lang = lang; }, [lang]);
    useEffect(() => {
        const mq = window.matchMedia("(prefers-color-scheme: dark)");
        const paint = () => { document.documentElement.dataset.theme = prefs.resolveTheme(settings.theme, mq.matches); };
        paint();
        mq.addEventListener("change", paint);
        return () => mq.removeEventListener("change", paint);
    }, [settings.theme]);

    const reload = useCallback(async () => {
        const id = ++request.current;
        try {
            const [next, shared, available] = await Promise.all([api.HubView(), api.HubSettings(), api.HubImportAvailable()]);
            if (id !== request.current) return;
            setView(next);
            setSettings(prefs.normalize(shared));
            setLayout(shared.layout ?? defaultLayout);
            setGroup((current) => next.groups[current] ? current : 0);
            setProblem(shared.problem);
            setCanImport(available);
        } catch {
            if (id === request.current) setError(true);
        }
    }, []);

    useEffect(() => {
        const show = () => {
            setQuery("");
            setError(false);
            search.current?.focus();
            void reload();
        };
        const off = on.hubShow(show);
        show();
        let mounted = true;
        void loadIcons().then((index) => { if (mounted) setIcons(index); });
        return () => { off(); mounted = false; ++request.current; };
    }, [reload]);

    const {groups, uncatalogued} = view ?? emptyView;
    const apps = visibleApps(view ?? emptyView, group, query);
    const chooseGroup = (index: number) => {
        setGroup(index);
        setQuery("");
    };

    async function open(action: () => Promise<void>) {
        if (opening.current) return;
        opening.current = true;
        setError(false);
        try { await action(); } catch { setError(true); }
        finally { opening.current = false; }
    }

    async function update(action: () => Promise<void>, focusSearch = false) {
        setBusy(true);
        setError(false);
        try {
            await action();
            if (focusSearch) search.current?.focus();
            await reload();
        } catch { setError(true); }
        finally { setBusy(false); }
    }

    function shortcuts(event: KeyboardEvent) {
        if (event.nativeEvent.isComposing || event.ctrlKey || event.metaKey) return;
        if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            void open(api.HubHide);
        } else if (/^[1-9]$/.test(event.key) &&
            (event.altKey || (settings.keyShortcuts && !query.trim() && event.target !== search.current))) {
            const index = Number(event.key) - 1;
            if (!groups[index]) return;
            event.preventDefault();
            chooseGroup(index);
        }
    }

    function groupArrows(event: KeyboardEvent<HTMLButtonElement>, index: number) {
        if (event.altKey || event.ctrlKey || event.metaKey) return;
        const step = event.key === "ArrowRight" || event.key === "ArrowDown" ? 1
            : event.key === "ArrowLeft" || event.key === "ArrowUp" ? -1 : 0;
        if (!step) return;
        event.preventDefault();
        const next = (index + step + groups.length) % groups.length;
        chooseGroup(next);
        event.currentTarget.parentElement?.querySelectorAll("button")[next]?.focus();
    }

    const warning = problem && tOpt(`hub.${problem}`);
    return (
        <main className="hub" onKeyDown={shortcuts}>
            <a className="hub-skip" href="#hub-results">{t("hub.skip")}</a>
            <header className="hub-header">
                <h1>{t("hub.title")}</h1>
                <button type="button" onClick={() => void open(api.HubHide)}>{t("common.close")}</button>
            </header>
            <form role="search" onSubmit={(event) => {
                event.preventDefault();
                if (apps[0]) void open(() => api.HubLaunch(apps[0].id));
            }}>
                <input ref={search} value={query} type="text" aria-label={t("hub.search")}
                       placeholder={t("hub.search")} onChange={(event) => setQuery(event.target.value)}/>
            </form>
            <div className="hub-content">
                {warning && <p role="status">{warning}</p>}
                {error && <p role="alert">{t("hub.error")}</p>}
                {groups.length > 0 && <nav className="hub-groups" aria-label={t("hub.groups")}>
                    {groups.map(({name, apps}, index) => (
                        <button key={name} type="button" aria-pressed={!query.trim() && group === index}
                                aria-keyshortcuts={index < 9 ? `Alt+${index + 1}` : undefined}
                                onClick={() => chooseGroup(index)} onKeyDown={(event) => groupArrows(event, index)}>
                            {index < 9 && <kbd aria-hidden>{index + 1}</kbd>}{" "}{name || t("hub.other")}{" "}({apps.length})
                        </button>
                    ))}
                </nav>}
                <section id="hub-results" tabIndex={-1} aria-labelledby="hub-results-title">
                    <h2 id="hub-results-title" className="sr-only">{t("hub.results")}</h2>
                    <span className={apps.length ? "sr-only" : undefined} role="status">
                        {apps.length ? t("hub.resultCount", {count: apps.length}) : t(!view && !error ? "hub.loading" : "hub.empty")}
                    </span>
                    {apps.length > 0 && <IconsContext.Provider value={icons}>
                        <ul className="hub-grid" style={{gridTemplateColumns: gridColumns(layout),
                            "--hub-icon": `${iconPixels[layout.icons]}px`} as CSSProperties}>
                            {apps.map((app) => <li key={app.id}>
                                <button type="button" title={layout.hideNames ? app.name : undefined}
                                        onClick={() => void open(() => api.HubLaunch(app.id))}>
                                    <HubAppIcon app={app} size={iconPixels[layout.icons]}/>
                                    <span className={layout.hideNames ? "sr-only" : undefined}>{app.name}</span>
                                </button>
                            </li>)}
                        </ul>
                    </IconsContext.Provider>}
                </section>
            </div>
            {!layout.hideFooter && <footer className="hub-footer">
                <button type="button" disabled={busy} onClick={() => void update(api.HubRefresh)}>{t("hub.refresh")}</button>
                {canImport && <button type="button" disabled={busy} onClick={() => void update(api.HubImport, true)}>{t("hub.import")}</button>}
                <button className="hub-badge" type="button" onClick={() => void open(api.HubOpenMain)}>
                    {t("hub.toCatalog", {count: uncatalogued.length})}
                </button>
            </footer>}
        </main>
    );
}

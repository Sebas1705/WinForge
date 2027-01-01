import type {WidgetsConfig} from "./widgets";
// Types mirror the JSON the Go backend sends, and the pure helpers the views
// share. Kept free of Wails imports so they can be unit-tested.

export interface App {
    id: string;
    name: string;
    category: string;
    description: string;
    homepage: string;
    license?: string;
    winget: string;
    publisher: string;
    admin?: boolean;
    openSource: boolean;
    requires?: string[];
    recipes?: string[];
    tagline?: { en: string; es: string };
    installed: boolean;
    version?: string;
    sources?: string[];
}

export interface ProfileApp {
    id: string;
    version?: string;
}

export interface Profile {
    id: string;
    name: string;
    description?: string;
    kind?: string;
    extends?: string[];
    apps?: ProfileApp[];
    recipes?: string[];
    widgets?: WidgetsConfig;
}

export interface ProfileInfo extends Profile {
    builtin: boolean;
    resolved: string[];
    resolvedRecipes: string[];
    /** How many things differ on this PC since the profile was last applied; 0 when none or never recorded. */
    changes?: number;
    /** Ids a saved profile names that this catalog does not have; installing skips them. */
    unknownApps?: string[];
}

export interface State {
    version: string;
    admin: boolean;
    apps: App[];
    profiles: ProfileInfo[];
    featured: string[];
    wingetError?: string;
    /** A run that stopped before finishing and can be continued. */
    pending?: { title: string; steps: Step[] };
    /** Apps of that run this catalog no longer has; they are not continued. */
    pendingSkipped?: string[];
    /** Set when WinForge could not open its settings folder at startup. */
    startupError?: string;
}

export interface Step {
    kind: "app" | "recipe" | "upgrade" | "uninstall" | "rollback" | "kit";
    id: string;
    name: string;
    version?: string;
    admin?: boolean;
}

export interface UpgradeInfo {
    id: string;
    name: string;
    publisher: string;
    current: string;
    available: string;
    /** Set while the person chose not to install this update: how, and until when or which version. */
    ignore?: "always" | "version" | "until";
    ignoreVersion?: string;
    ignoreUntil?: string;
}

export interface Plan {
    steps: Step[];
    alreadyInstalled: string[];
    skippedRecipes?: string[];
    needsAdmin: boolean;
}

export type StepStatus = "pending" | "running" | "ok" | "failed" | "skipped";

export interface InstallEvent {
    step: Step;
    status: "start" | "output" | "ok" | "skipped" | "failed";
    line?: string;
    error?: string;
    /** Why a step failed (or "reboot" on one that needs a restart); see Go install.Explain. */
    reason?: string;
    /** Download progress, 1-100, on output lines that carry it. */
    percent?: number;
}

export type Reason = "admin" | "busy" | "network" | "hash" | "cancelled" | "reboot" | "disk" | "installer";

export interface Filter {
    query: string;
    category: string;
    installed: "all" | "installed" | "missing";
    openSourceOnly: boolean;
    /** Sub-category under `category` ("emulators" for "gaming/emulators"); "" for all, "-" for apps with none. */
    sub?: string;
}

export function categories(apps: App[]): string[] {
    return [...new Set(apps.map((a) => a.category.split("/")[0]))].sort();
}

/** The part of a category after the first slash, or "-" when it has none. */
export const subCategory = (a: App): string => a.category.split("/")[1] ?? "-";

/** Sub-categories of a category with how many apps each has, biggest first. */
export function subCategories(apps: App[], top: string): { sub: string; count: number }[] {
    const n = new Map<string, number>();
    for (const a of apps) if (a.category.split("/")[0] === top) n.set(subCategory(a), (n.get(subCategory(a)) ?? 0) + 1);
    return [...n].map(([sub, count]) => ({sub, count})).sort((a, b) => b.count - a.count || a.sub.localeCompare(b.sub));
}

export function filterApps(apps: App[], f: Filter): App[] {
    const q = f.query.trim().toLowerCase();
    return apps.filter((a) => {
        if (f.category && a.category.split("/")[0] !== f.category) return false;
        if (f.category && f.sub && subCategory(a) !== f.sub) return false;
        if (f.installed === "installed" && !a.installed) return false;
        if (f.installed === "missing" && a.installed) return false;
        if (f.openSourceOnly && !a.openSource) return false;
        if (!q) return true;
        return [a.id, a.name, a.description, a.publisher, a.category, a.winget]
            .some((s) => s.toLowerCase().includes(q));
    });
}

export function slugify(name: string): string {
    const s = name.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "")
        .replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 60);
    return s || "profile";
}

/** Builds an unsaved profile from a set of selected app ids. */
export function selectionProfile(ids: Iterable<string>, name = "Selection"): Profile {
    return {
        id: slugify(name),
        name,
        kind: "custom",
        apps: [...ids].sort().map((id) => ({id})),
    };
}

/** Next status of a step after an event; events for other statuses keep it. */
export function applyEvent(prev: StepStatus, e: InstallEvent): StepStatus {
    switch (e.status) {
        case "start": return "running";
        case "ok": return "ok";
        case "failed": return "failed";
        case "skipped": return "skipped";
        default: return prev;
    }
}

/**
 * A profile id and display name that collide with nothing that exists. Saving
 * under an existing id would silently replace a profile, or fail against a
 * built-in one, so a duplicate gets "-2", "-3"... and "(2)", "(3)"...
 */
export function uniqueProfile(name: string, takenIds: Iterable<string>, takenNames: Iterable<string> = []): { id: string; name: string } {
    const ids = new Set(takenIds);
    const names = new Set([...takenNames].map((n) => n.trim().toLowerCase()));
    const base = slugify(name);
    let n = 1;
    let id = base;
    let label = name.trim();
    while (ids.has(id) || names.has(label.toLowerCase())) {
        n++;
        id = `${base}-${n}`;
        label = `${name.trim()} (${n})`;
    }
    return {id, name: label};
}

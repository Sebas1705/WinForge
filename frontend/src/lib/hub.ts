import type {LangSetting, Theme} from "./settings";

export interface HubApp { id: string; name: string; catalogId: string }
export interface HubGroup { name: string; apps: HubApp[] }
export interface HubView { groups: HubGroup[]; uncatalogued: HubApp[] }
export interface HubEntry { name: string; group: string; hidden: boolean }
export interface HubEditView extends HubView { entries: Record<string, HubEntry>; problem: string }
export interface HubSettings {
    enabled: boolean;
    hotkey: string;
    language: LangSetting;
    theme: Theme;
    problem: string;
    layout?: HubLayout;
}

export type HubSize = "small" | "medium" | "large";
export interface HubLayout {
    window: HubSize;
    icons: HubSize;
    columns: number;
    hideNames: boolean;
    hideFooter: boolean;
}
export const defaultLayout: HubLayout = {window: "small", icons: "small", columns: 0, hideNames: false, hideFooter: false};
export const iconPixels: Record<HubSize, number> = {small: 32, medium: 40, large: 48};

/** The grid columns: as many as fit, or the chosen number, fewer when they would not fit. */
export function gridColumns({columns, hideNames, icons}: HubLayout): string {
    const narrowest = hideNames ? `${iconPixels[icons] + 24}px` : columns ? "5rem" : "7.5rem";
    const column = columns ? `max(${narrowest}, (100% - ${(columns - 1) * 8}px) / ${columns})` : narrowest;
    return `repeat(auto-fill, minmax(min(100%, ${column}), 1fr))`;
}

function searchKey(value: string) {
    return value.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

export function visibleApps(view: HubView, group: number, query: string): HubApp[] {
    const term = searchKey(query.trim());
    if (!term) return view.groups[group]?.apps ?? [];
    return [...view.groups.flatMap((g) => g.apps), ...view.uncatalogued]
        .filter((app) => searchKey(app.name).includes(term));
}

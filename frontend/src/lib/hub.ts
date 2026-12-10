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

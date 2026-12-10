export interface HubApp { id: string; name: string; catalogId: string }
export interface HubGroup { name: string; apps: HubApp[] }
export interface HubView { groups: HubGroup[]; uncatalogued: HubApp[] }

function searchKey(value: string) {
    return value.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

export function visibleApps(view: HubView, group: number, query: string): HubApp[] {
    const term = searchKey(query.trim());
    if (!term) return view.groups[group]?.apps ?? [];
    return [...view.groups.flatMap((g) => g.apps), ...view.uncatalogued]
        .filter((app) => searchKey(app.name).includes(term));
}

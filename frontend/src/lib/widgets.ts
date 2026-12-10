export type CardId = "disks" | "projects";
export const cardIds: CardId[] = ["disks", "projects"];

export interface WidgetCard {
    on: boolean; x: number; y: number; placed: boolean; scale: number; accent: string; title: string; rows: number;
    folders: string[]; drives: string[]; onlyChanged: boolean; warnAt: number; criticalAt: number;
}
export interface WidgetsConfig { version: number; language: string; cards: Record<string, WidgetCard> }
export interface WidgetsState { config: WidgetsConfig; installed: boolean; drives: string[]; otherSkins: string[] }
export interface WidgetsImport { file: string; cards: string[]; missing: string[] }

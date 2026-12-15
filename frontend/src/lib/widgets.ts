export type CardId = "github" | "reviews" | "projects" | "disks" | "runners" | "docker" | "ai" | "monitor";
export const cardIds: CardId[] = ["github", "reviews", "projects", "disks", "runners", "docker", "ai", "monitor"];
export const monitorSections = ["cpu", "gpu", "ram", "network"] as const;

export interface WidgetCard {
    on: boolean; x: number; y: number; placed: boolean; scale: number; accent: string; title: string; rows: number;
    folders: string[]; drives: string[]; onlyChanged: boolean; warnAt: number; criticalAt: number;
    include: string[] | null; exclude: string[] | null; filter: string; hidden: string[] | null;
    hideUsage: boolean; hideOllama: boolean; hideClaude: boolean;
    click: "open" | "stop" | "restart"; autoRestart: boolean;
}
export interface WidgetsConfig { version: number; language: string; cards: Record<string, WidgetCard> }
export interface WidgetsState { config: WidgetsConfig; installed: boolean; drives: string[]; otherSkins: string[] }
export interface WidgetsImport { file: string; cards: string[]; missing: string[]; folders?: string[] }

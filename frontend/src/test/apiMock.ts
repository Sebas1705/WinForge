import {act} from "@testing-library/react";
import {vi} from "vitest";
import type {KitProgress, StorageProgress} from "../api";
import type {InstallEvent, Profile, State} from "../lib/model";
import {load as loadPreferences} from "../lib/settings";
import {autoApi, resetAuto} from "./autoMock";
import {assistantApi, resetAssistant} from "./assistantMock";
import {diagApi, resetDiag} from "./diagMock";
import {makeState, planFor} from "./fixtures";

type Handler<T> = (e: T) => void;
const handlers = {
    hubShow: new Set<() => void>(),
    launchTarget: new Set<Handler<string>>(),
    scan: new Set<Handler<{ scan: "pc" | "health"; step: string }>>(),
    gameProgress: new Set<Handler<{ id: string; done: number; total: number }>>(),
    install: new Set<Handler<InstallEvent>>(),
    done: new Set<Handler<string[] | null>>(),
    progress: new Set<Handler<{ done: number; total: number }>>(),
    storageProgress: new Set<Handler<StorageProgress>>(),
    kitProgress: new Set<Handler<KitProgress>>(),
};

/** Every call the app can make into Go, as a spy. Defaults describe a quiet, healthy PC. */
export const api = {
    Mode: vi.fn(), HubView: vi.fn(), HubRefresh: vi.fn(), HubLaunch: vi.fn(), HubIcon: vi.fn(), HubHide: vi.fn(),
    HubOpenMain: vi.fn(), HubProblem: vi.fn(), HubImportAvailable: vi.fn(), HubImport: vi.fn(),
    HubEditView: vi.fn(), HubSettings: vi.fn(), HubSetPreferences: vi.fn(), HubSetLayout: vi.fn(), HubSetEnabled: vi.fn(), HubSetHotkey: vi.fn(), HubSave: vi.fn(),
    GetState: vi.fn(), Plan: vi.fn(), Apply: vi.fn(), Cancel: vi.fn(), SaveProfile: vi.fn(), DeleteProfile: vi.fn(),
    ProfileFromPC: vi.fn(), ExportProfile: vi.fn(), ExportWinget: vi.fn(), ExportConfigure: vi.fn(), ProfileDrift: vi.fn(), AcceptProfileState: vi.fn(), PickProfileFile: vi.fn(), CompareFile: vi.fn(), CompareCode: vi.fn(), CompareFiles: vi.fn(), ExportScript: vi.fn(), ImportProfile: vi.fn(),
    RestartAsAdmin: vi.fn(), OpenURL: vi.fn(), CheckUpdate: vi.fn(), InstallUpdate: vi.fn(), Upgrades: vi.fn(), PlanUpgrades: vi.fn(),
    ApplyUpgrades: vi.fn(), IgnoreUpdate: vi.fn(), ProfilesFolder: vi.fn(), SetProfilesFolder: vi.fn(), ResetProfilesFolder: vi.fn(), StopIgnoringUpdate: vi.fn(), HealthScan: vi.fn(), HealthUpdates: vi.fn(), HealthHistory: vi.fn(), HealthHistoryClear: vi.fn(), Battery: vi.fn(), EOLReport: vi.fn(), SaveTextFile: vi.fn(), OpenLink: vi.fn(),
    ResumePending: vi.fn(), PlanPending: vi.fn(), DiscardPending: vi.fn(), PlanUninstall: vi.fn(), ApplyUninstall: vi.fn(),
    InstallWinget: vi.fn(), ShareCode: vi.fn(), ImportCode: vi.fn(), BackupSets: vi.fn(), PickFolder: vi.fn(), WidgetsState: vi.fn(), WidgetsSave: vi.fn(), WidgetsKeepPositions: vi.fn(), WidgetsExport: vi.fn(), WidgetsPreviewImport: vi.fn(), WidgetsImport: vi.fn(), WidgetsToProfile: vi.fn(), WidgetsPreviewProfile: vi.fn(), CreateBackup: vi.fn(), PrepareBackup: vi.fn(),
    PickBackup: vi.fn(), RestoreSettings: vi.fn(), RestoreFolders: vi.fn(), PickRestoreCopy: vi.fn(), RestoreOpen: vi.fn(), RestorePreview: vi.fn(), RestoreApply: vi.fn(), RestoreRecord: vi.fn(), RestoreSetDest: vi.fn(), Emulation: vi.fn(), PatchROM: vi.fn(),
    PlanRepairs: vi.fn(), ApplyRepairs: vi.fn(), RestartPC: vi.fn(), CancelRestart: vi.fn(),
    GamesState: vi.fn(), SetGamesRoot: vi.fn(), InstallGame: vi.fn(), RemoveGame: vi.fn(), PlayGame: vi.fn(), OpenGameFolder: vi.fn(),
    StorageVolumes: vi.fn(), StorageDefaults: vi.fn(), StorageScan: vi.fn(), StorageClean: vi.fn(), StorageBigFiles: vi.fn(),
    StorageFolders: vi.fn(), StorageDuplicates: vi.fn(), StorageRecycle: vi.fn(), StorageReveal: vi.fn(), StartupList: vi.fn(), StartupSet: vi.fn(), StartupReveal: vi.fn(), StorageProjects: vi.fn(), StorageProjectsClean: vi.fn(), StorageVirtualDisks: vi.fn(), StorageCancel: vi.fn(),
    EnvScan: vi.fn(), EnvFix: vi.fn(), EnvBackups: vi.fn(), EnvRestore: vi.fn(), FeaturesList: vi.fn(), WSLInfo: vi.fn(),
    PrivacyList: vi.fn(), PrivacyApply: vi.fn(), PrivacyReset: vi.fn(), PrivacyBackups: vi.fn(), PrivacyRestore: vi.fn(),
    ServicesList: vi.fn(), ServicesSetMode: vi.fn(), ServicesRestore: vi.fn(), TasksList: vi.fn(), TasksSetEnabled: vi.fn(), TasksRestore: vi.fn(),
    HistoryList: vi.fn(), HistoryRollbackPlan: vi.fn(), HistoryRollback: vi.fn(),
    UninstallList: vi.fn(), UninstallApps: vi.fn(), UninstallVerify: vi.fn(), LeftoversFind: vi.fn(), LeftoversRecycle: vi.fn(),
    ...autoApi, ...diagApi, ...assistantApi,
    KitPrepare: vi.fn(), KitCreate: vi.fn(), KitOpen: vi.fn(), KitPlan: vi.fn(), KitInstall: vi.fn(), KitVerify: vi.fn(), KitCancel: vi.fn(),
    ...autoApi,
};

export function resetApi(state: State = makeState()): void {
    for (const h of Object.values(handlers)) h.clear();
    for (const fn of Object.values(api)) fn.mockReset();
    resetAuto();
    resetDiag();
    resetAssistant();
    api.Mode.mockResolvedValue("main");
    api.HubView.mockResolvedValue({groups: [], uncatalogued: []});
    api.HubRefresh.mockResolvedValue(undefined);
    api.HubLaunch.mockResolvedValue(undefined);
    api.HubIcon.mockResolvedValue("");
    api.HubHide.mockResolvedValue(undefined);
    api.HubOpenMain.mockResolvedValue(undefined);
    api.HubProblem.mockResolvedValue("");
    api.HubSettings.mockImplementation(async () => {
        const {language, theme} = loadPreferences();
        return {enabled: false, hotkey: "Ctrl+Shift+Space", language, theme, problem: await api.HubProblem()};
    });
    api.HubEditView.mockResolvedValue({groups: [], uncatalogued: [], entries: {}, problem: ""});
    api.HubSetPreferences.mockResolvedValue(undefined);
    api.HubSetLayout.mockResolvedValue(undefined);
    api.HubSetEnabled.mockResolvedValue(undefined);
    api.HubSetHotkey.mockResolvedValue(undefined);
    api.HubSave.mockResolvedValue(undefined);
    api.HubImportAvailable.mockResolvedValue(false);
    api.HubImport.mockResolvedValue(undefined);
    api.GetState.mockImplementation(async () => structuredClone(state));
    api.Plan.mockImplementation(async (p: Profile) => planFor(p));
    api.Apply.mockResolvedValue(undefined);
    api.Cancel.mockResolvedValue(undefined);
    api.SaveProfile.mockResolvedValue(undefined);
    api.DeleteProfile.mockResolvedValue(undefined);
    api.OpenURL.mockResolvedValue(undefined);
    api.OpenLink.mockResolvedValue(undefined);
    api.RestartAsAdmin.mockResolvedValue(undefined);
    api.CheckUpdate.mockResolvedValue({current: "v0.0.0-test", latest: "", available: false, url: "", notes: ""});
    api.Upgrades.mockResolvedValue([]);
    api.IgnoreUpdate.mockResolvedValue([]);
    api.ProfileDrift.mockResolvedValue({hasBaseline: false, removed: [], added: [], updated: [], count: 0});
    api.AcceptProfileState.mockResolvedValue(undefined);
    api.ProfilesFolder.mockResolvedValue({path: "C:\\Users\\me\\AppData\\Roaming\\WinForge\\profiles", default: "C:\\Users\\me\\AppData\\Roaming\\WinForge\\profiles", custom: false, count: 2});
    api.StopIgnoringUpdate.mockResolvedValue([]);
    api.SaveTextFile.mockResolvedValue("C:\\report.md");
    api.ExportProfile.mockResolvedValue("");
    api.ResumePending.mockResolvedValue(undefined);
    api.DiscardPending.mockResolvedValue(undefined);
    api.ApplyUninstall.mockResolvedValue(undefined);
    api.InstallWinget.mockResolvedValue(undefined);
    api.BackupSets.mockResolvedValue([]);
    api.Emulation.mockResolvedValue({systems: [], emulators: {}, sources: []});
    api.GamesState.mockResolvedValue({root: "C:\WinForge Games", games: [], installed: {}, launchers: {}});
    api.RemoveGame.mockResolvedValue(undefined);
    api.ApplyRepairs.mockResolvedValue(undefined);
    api.RestartPC.mockResolvedValue(undefined);
    api.CancelRestart.mockResolvedValue(undefined);
    api.PlanRepairs.mockImplementation(async (ids: string[]) => ({steps: ids.map((id) => ({kind: "recipe", id, name: id, admin: true})), alreadyInstalled: [], needsAdmin: true}));
    api.StorageVolumes.mockResolvedValue([]);
    api.StorageDefaults.mockResolvedValue({
        home: "C:\\Users\\me", downloads: "C:\\Users\\me\\Downloads", documents: "C:\\Users\\me\\Documents",
        pictures: "C:\\Users\\me\\Pictures", videos: "C:\\Users\\me\\Videos",
    });
    api.StorageScan.mockResolvedValue([]);
    api.StorageClean.mockResolvedValue({freedBytes: 0, files: 0, failed: 0, outcomes: []});
    api.StorageBigFiles.mockResolvedValue([]);
    api.StorageFolders.mockResolvedValue([]);
    api.StorageDuplicates.mockResolvedValue([]);
    api.StorageRecycle.mockResolvedValue({moved: 0, freedBytes: 0, failed: []});
    api.StorageReveal.mockResolvedValue(undefined);
    api.StartupList.mockResolvedValue([]);
    api.HealthHistory.mockResolvedValue({snapshots: [], statements: [], enough: false});
    api.HealthHistoryClear.mockResolvedValue(undefined);
    api.EOLReport.mockResolvedValue({asOf: "2026-11-17", ageDays: 0, stale: false, findings: []});
    api.Battery.mockResolvedValue({present: false, batteries: [], designMWh: 0, fullMWh: 0, healthPct: 0, cycles: null, verdict: "unknown", history: [], goodMinPct: 80, replaceBelowPct: 60});
    api.StartupSet.mockResolvedValue([]);
    api.StartupReveal.mockResolvedValue(undefined);
    api.ServicesList.mockResolvedValue([]);
    api.ServicesSetMode.mockResolvedValue([]);
    api.ServicesRestore.mockResolvedValue([]);
    api.TasksList.mockResolvedValue([]);
    api.TasksSetEnabled.mockResolvedValue([]);
    api.TasksRestore.mockResolvedValue([]);
    api.UninstallList.mockResolvedValue({apps: [], removed: []});
    api.UninstallApps.mockResolvedValue(undefined);
    api.UninstallVerify.mockResolvedValue({removed: [], still: []});
    api.LeftoversFind.mockResolvedValue({appId: "", appName: "", candidates: [], searched: []});
    api.LeftoversRecycle.mockResolvedValue({moved: 0, freedBytes: 0, failed: []});
    api.KitPrepare.mockResolvedValue({folder: "", apps: [], notIncluded: [], needBytes: 0, freeBytes: 0, freeKnown: false, enough: true, existingKit: false});
    api.KitCancel.mockResolvedValue(undefined);
    api.KitInstall.mockResolvedValue(undefined);
    api.KitVerify.mockResolvedValue({installed: [], missing: []});
    api.KitPlan.mockImplementation(async (ids: string[]) => ({steps: ids.map((id) => ({kind: "kit", id, name: id})), alreadyInstalled: [], needsAdmin: false}));
    api.StorageProjects.mockResolvedValue([]);
    api.StorageProjectsClean.mockResolvedValue({freedBytes: 0, removed: 0, files: 0, failed: [], reasons: []});
    api.StorageVirtualDisks.mockResolvedValue([]);
    api.StorageCancel.mockResolvedValue(undefined);
    api.EnvScan.mockResolvedValue({findings: [], userPath: [], machinePath: [], tools: [], vars: []});
    api.EnvFix.mockResolvedValue({applied: 0, failed: [], backupId: ""});
    api.EnvBackups.mockResolvedValue([]);
    api.EnvRestore.mockResolvedValue(undefined);
    api.PrivacyList.mockResolvedValue([]);
    api.PrivacyApply.mockResolvedValue({applied: 0, skipped: [], failed: [], backupId: ""});
    api.PrivacyReset.mockResolvedValue({applied: 0, skipped: [], failed: [], backupId: ""});
    api.PrivacyBackups.mockResolvedValue([]);
    api.PrivacyRestore.mockResolvedValue({restored: [], changedSince: [], failed: []});
    api.FeaturesList.mockResolvedValue([]);
    api.WSLInfo.mockResolvedValue({installed: false, defaultVersion: 0, distros: []});
    api.HistoryList.mockResolvedValue({entries: [], total: 0, apps: []});
    api.HistoryRollback.mockResolvedValue(undefined);
    api.PlayGame.mockResolvedValue(undefined);
    api.OpenGameFolder.mockResolvedValue(undefined);
    api.PlanPending.mockImplementation(async () => ({steps: [], alreadyInstalled: [], needsAdmin: false}));
    api.PlanUninstall.mockImplementation(async (ids: string[]) => ({steps: ids.map((id) => ({kind: "uninstall", id, name: id})), alreadyInstalled: [], needsAdmin: false}));
}

/** Stands in for the ./api module. */
export const moduleMock = {
    api,
    errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
    on: {
        launchTarget: (fn: Handler<string>) => { handlers.launchTarget.add(fn); return () => handlers.launchTarget.delete(fn); },
        hubShow: (fn: () => void) => { handlers.hubShow.add(fn); return () => handlers.hubShow.delete(fn); },
        gameProgress: (fn: Handler<{ id: string; done: number; total: number }>) => { handlers.gameProgress.add(fn); return () => handlers.gameProgress.delete(fn); },
        scan: (fn: Handler<{ scan: "pc" | "health"; step: string }>) => { handlers.scan.add(fn); return () => handlers.scan.delete(fn); },
        install: (fn: Handler<InstallEvent>) => { handlers.install.add(fn); return () => handlers.install.delete(fn); },
        done: (fn: Handler<string[] | null>) => { handlers.done.add(fn); return () => handlers.done.delete(fn); },
        progress: (fn: Handler<{ done: number; total: number }>) => { handlers.progress.add(fn); return () => handlers.progress.delete(fn); },
        storageProgress: (fn: Handler<StorageProgress>) => { handlers.storageProgress.add(fn); return () => handlers.storageProgress.delete(fn); },
        kitProgress: (fn: Handler<KitProgress>) => { handlers.kitProgress.add(fn); return () => handlers.kitProgress.delete(fn); },
    },
};

/** Events the Go side would emit while a plan runs. */
export const emit = {
    launchTarget: (target: string) => act(() => { handlers.launchTarget.forEach((h) => h(target)); }),
    hubShow: () => act(() => { handlers.hubShow.forEach((h) => h()); }),
    gameProgress: (id: string, done: number, total: number) => act(() => { handlers.gameProgress.forEach((h) => h({id, done, total})); }),
    scan: (scan: "pc" | "health", step: string) => act(() => { handlers.scan.forEach((h) => h({scan, step})); }),
    install: (e: InstallEvent) => act(() => { handlers.install.forEach((h) => h(e)); }),
    storageProgress: (e: StorageProgress) => act(() => { handlers.storageProgress.forEach((h) => h(e)); }),
    kitProgress: (e: KitProgress) => act(() => { handlers.kitProgress.forEach((h) => h(e)); }),
    done: (failed: string[] | null = []) => act(() => { handlers.done.forEach((h) => h(failed)); }),
};

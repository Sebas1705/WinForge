import {render, screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, describe, expect, it, vi} from "vitest";
import type {BackupPreview, Coverage} from "../api";
import App from "../App";
import {backupEn, backupEs} from "../lib/i18n.backup";
import {api, emit, resetApi} from "./apiMock";
import {makeState} from "./fixtures";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const step = (id: string, name: string) => ({kind: "app" as const, id, name});

async function openApp(state = makeState()) {
    api.GetState.mockImplementation(async () => structuredClone(state));
    const user = userEvent.setup();
    render(<App/>);
    await screen.findByText(/catalog apps found/);
    return user;
}

async function go(user: ReturnType<typeof userEvent.setup>, tab: RegExp) {
    await user.click(within(screen.getByRole("navigation", {name: "Main menu"})).getByRole("button", {name: tab}));
}

beforeEach(() => {
    localStorage.setItem("winforge.tour", "1");
    resetApi();
});

const preview = (o: Partial<BackupPreview> = {}): BackupPreview => ({
    host: "PC-VIEJO", app: "v0.6.0", createdAt: "2026-10-01 10:00", intact: true, checked: true, problems: [],
    sets: [{id: "vscode", files: 4, new: 3, changed: 1, same: 0}, {id: "git", files: 1, new: 0, changed: 0, same: 1}],
    apps: [{id: "firefox", name: "Firefox", installed: false}, {id: "vlc", name: "VLC", installed: true}], missing: 1, unknown: [],
    profile: {id: "backup", name: "Backup PC-VIEJO", kind: "custom", apps: [{id: "firefox"}, {id: "vlc"}]},
    folders: [{name: "Proyectos", dir: "folders/1", files: 7, bytes: 4096, skipped: 0}], ...o,
});

const everything = () => screen.getByRole("checkbox", {name: "Everything on this PC"});

describe("creating a backup", () => {
    it("lists what exists and creates a verified backup of what is ticked", async () => {
        api.BackupSets.mockResolvedValue([{id: "vscode", files: 4, bytes: 2048}, {id: "git", files: 1, bytes: 90}]);
        api.CreateBackup.mockResolvedValue({path: "C:\\b.zip", files: 5, bytes: 2138, apps: 1, folders: 0, verified: true, problems: 0, skipped: 0});
        const user = await openApp();
        await go(user, /Settings backup/);
        await screen.findByText("Visual Studio Code");
        await user.click(everything());
        await user.click(screen.getByRole("checkbox", {name: "Git"}));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        await waitFor(() => expect(api.CreateBackup).toHaveBeenCalledWith({sets: ["vscode"], apps: true, folders: [], full: false, repoRoot: ""}));
        // The result line, the toast and the Tasks list all say it.
        const saved = await screen.findAllByText(/Backup saved to C:\\b.zip: 5 files, 2 KB\. Read back and checked/);
        expect(saved.some((el) => el.classList.contains("resultline"))).toBe(true);
        const tasks = screen.getByRole("heading", {name: "Tasks", level: 2}).closest("section") as HTMLElement;
        expect(within(tasks).getByText("Done")).toBeInTheDocument();
    });

    it("says so when the saved file does not pass its own check", async () => {
        api.BackupSets.mockResolvedValue([{id: "git", files: 1, bytes: 90}]);
        api.CreateBackup.mockResolvedValue({path: "C:\\b.zip", files: 1, bytes: 90, apps: 0, folders: 0, verified: false, problems: 2, skipped: 0});
        const user = await openApp();
        await go(user, /Settings backup/);
        await screen.findByText("Git");
        await user.click(everything());
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        expect((await screen.findAllByText(/did not pass its own check \(2 problems\)/)).length).toBeGreaterThan(0);
    });

    it("adds and removes the folders of the user", async () => {
        api.PickFolder.mockResolvedValueOnce("D:\\Proyectos").mockResolvedValueOnce("D:\\Proyectos").mockResolvedValueOnce("E:\\Fotos");
        api.CreateBackup.mockResolvedValue({path: "", files: 0, bytes: 0, apps: 0, folders: 0, verified: false, problems: 0, skipped: 0});
        const user = await openApp();
        await go(user, /Settings backup/);
        await user.click(await screen.findByRole("button", {name: "Add a folder…"}));
        await user.click(screen.getByRole("button", {name: "Add a folder…"})); // the same folder twice is one folder
        await user.click(screen.getByRole("button", {name: "Add a folder…"}));
        expect(screen.getByRole("button", {name: "Remove Proyectos"})).toBeInTheDocument();
        expect(screen.getAllByRole("button", {name: /^Remove /}).length).toBe(2);
        await user.click(screen.getByRole("button", {name: "Remove Fotos"}));
        await user.click(everything());
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        await waitFor(() => expect(api.CreateBackup).toHaveBeenCalledWith(expect.objectContaining({folders: ["D:\\Proyectos"]})));
    });

    it("will not create an empty backup", async () => {
        const user = await openApp(makeState({apps: []}));
        await go(user, /Settings backup/);
        await user.click(await screen.findByRole("checkbox", {name: "Everything on this PC"}));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        expect(await screen.findByText("Pick at least one thing to include.")).toBeInTheDocument();
        expect(api.CreateBackup).not.toHaveBeenCalled();
    });
});

const coverage = (o: Partial<Coverage> = {}): Coverage => ({
    counts: {apps: 3, packages: 12, programs: 40, games: 2, env: 5, features: 1, npm: 4, go: 1, ollama: 0, repos: 6, recipes: 0, profiles: 2, sets: 1, folders: 0},
    gaps: [{source: "ollama", reason: "ollama is not running"}],
    onlyHere: [{path: "tools/scratch"}],
    recipes: [],
    suspects: ["D:\\Proyectos\\app\\.env"],
    ...o,
});

describe("a copy of everything on this PC", () => {
    async function open() {
        api.BackupSets.mockResolvedValue([{id: "git", files: 1, bytes: 90}]);
        api.PickFolder.mockResolvedValue("D:\\Proyectos");
        api.PrepareBackup.mockResolvedValue(coverage());
        api.CreateBackup.mockResolvedValue({path: "C:\\b.zip", files: 1, bytes: 90, apps: 3, folders: 1, verified: true, problems: 0, skipped: 0});
        const user = await openApp();
        await go(user, /Settings backup/);
        await screen.findByText("Git");
        return user;
    }

    it("is ticked by default and says what it leaves out before anything is saved", async () => {
        const user = await open();
        expect(everything()).toBeChecked();
        await user.click(screen.getByRole("button", {name: "Add a folder…"}));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        const review = await screen.findByRole("region", {name: "Before you save"});
        expect(within(review).getByText(/ollama is not running/)).toBeInTheDocument();
        expect(within(review).getByText("tools/scratch")).toBeInTheDocument();
        expect(within(review).getByText("D:\\Proyectos\\app\\.env")).toBeInTheDocument();
        expect(within(review).getByText(/not encrypted/)).toBeInTheDocument();
        expect(api.CreateBackup).not.toHaveBeenCalled();
        await user.click(within(review).getByRole("button", {name: "Save copy…"}));
        await waitFor(() => expect(api.CreateBackup).toHaveBeenCalledWith({sets: ["git"], apps: true, folders: ["D:\\Proyectos"], full: true, repoRoot: ""}));
        expect((await screen.findAllByText(/Backup saved to/)).length).toBeGreaterThan(0);
        expect(screen.queryByRole("region", {name: "Before you save"})).not.toBeInTheDocument();
    });

    it("starts suspect recipes unticked and sends the recipes left out", async () => {
        const user = await open();
        api.PrepareBackup.mockResolvedValue(coverage({
            recipes: ["recipes/a.yml", "recipes/b.yml", "recipes/suspect.yml"],
            suspects: ["recipes/suspect.yml"],
        }));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        const review = await screen.findByRole("region", {name: "Before you save"});
        const a = within(review).getByRole("checkbox", {name: "recipes/a.yml"});
        const b = within(review).getByRole("checkbox", {name: "recipes/b.yml"});
        const suspect = within(review).getByRole("checkbox", {name: "recipes/suspect.yml"});
        expect(a).toBeChecked();
        expect(b).toBeChecked();
        expect(suspect).not.toBeChecked();
        expect(within(review).getByText("May hold a secret")).toBeInTheDocument();
        await user.click(a);
        await user.click(within(review).getByRole("button", {name: "Save copy…"}));
        await waitFor(() => expect(api.CreateBackup).toHaveBeenCalledWith(
            expect.objectContaining({excludeRecipes: ["recipes/a.yml", "recipes/suspect.yml"]}),
        ));
    });

    it("can leave out a chosen folder that holds a suspect file", async () => {
        const user = await open();
        await user.click(screen.getByRole("button", {name: "Add a folder…"}));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        api.PrepareBackup.mockResolvedValue(coverage({suspects: []}));
        await user.click(await screen.findByRole("button", {name: "Leave out Proyectos"}));
        await waitFor(() => expect(api.PrepareBackup).toHaveBeenLastCalledWith(expect.objectContaining({folders: []})));
        const review = await screen.findByRole("region", {name: "Before you save"});
        expect(within(review).queryByText(/\.env/)).not.toBeInTheDocument();
        expect(screen.queryByRole("button", {name: "Remove Proyectos"})).not.toBeInTheDocument();
    });

    it("takes the folder of the repositories, and drops a review that no longer matches", async () => {
        const user = await open();
        await user.click(screen.getByRole("button", {name: "Choose the repositories folder…"}));
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        await screen.findByRole("region", {name: "Before you save"});
        expect(api.PrepareBackup).toHaveBeenCalledWith(expect.objectContaining({repoRoot: "D:\\Proyectos"}));
        await user.click(screen.getByRole("checkbox", {name: "Git"}));
        expect(screen.queryByRole("region", {name: "Before you save"})).not.toBeInTheDocument();
    });

    it("says how many files could not be read", async () => {
        const user = await open();
        api.CreateBackup.mockResolvedValue({path: "C:\\b.zip", files: 1, bytes: 90, apps: 3, folders: 0, verified: true, problems: 0, skipped: 2});
        await user.click(screen.getByRole("button", {name: "Create backup…"}));
        await user.click(await screen.findByRole("button", {name: "Save copy…"}));
        expect((await screen.findAllByText(/2 files could not be read/)).length).toBeGreaterThan(0);
    });

    it("has Spanish text", () => {
        for (const key of ["backup.full", "backup.review", "backup.review.plain", "backup.review.save", "backup.leaveOut", "backup.skipped", "backup.review.recipes", "backup.review.recipeSuspect"] as const) {
            expect(backupEs[key]).toBeTruthy();
            expect(backupEs[key]).not.toBe(backupEn[key]);
        }
    });
});

describe("rebuilding from a backup", () => {
    async function open(p = preview()) {
        api.PickBackup.mockResolvedValue(p);
        const user = await openApp();
        await go(user, /Settings backup/);
        await user.click(await screen.findByRole("button", {name: "Rebuild from a backup"}));
        await user.click(screen.getByRole("button", {name: "Choose a backup…"}));
        await screen.findByText(/From PC-VIEJO/);
        return user;
    }

    it("shows where it is from, that it is intact, and what each stage would do", async () => {
        await open();
        expect(screen.getByText("Checked: nothing was altered or damaged.")).toBeInTheDocument();
        expect(screen.getByText("1 to install, 1 already on this PC.")).toBeInTheDocument();
        expect(screen.getByText("3 new · 1 changed · 0 same")).toBeInTheDocument();
        expect(screen.getByRole("checkbox", {name: "Visual Studio Code"})).toBeChecked();
        expect(screen.getByRole("checkbox", {name: "Git"})).not.toBeChecked(); // nothing to change
    });

    it("warns when files were altered or damaged", async () => {
        await open(preview({intact: false, problems: ["git/home/.gitconfig", "profile.json"]}));
        expect(screen.getByRole("alert")).toHaveTextContent("2 files are damaged or were changed");
    });

    it("says so for an old backup that cannot be checked", async () => {
        await open(preview({checked: false}));
        expect(screen.getByText("An older backup without checksums, so it cannot be checked.")).toBeInTheDocument();
    });

    it("installs the apps first, and restores settings and folders only after that dialog closes", async () => {
        api.RestoreSettings.mockResolvedValue({restored: 4, unchanged: 0, backedUp: 0, extensions: 2, skipped: []});
        api.RestoreFolders.mockResolvedValue({written: 7, same: 0, kept: 0, skipped: [], dest: "D:\\Nuevo"});
        api.PickFolder.mockResolvedValue("D:\\Nuevo");
        api.Plan.mockResolvedValue({steps: [step("firefox", "Firefox")], alreadyInstalled: [], needsAdmin: false});
        const user = await open();
        await user.click(screen.getByRole("button", {name: "Choose a folder…"}));
        await user.click(screen.getByRole("button", {name: "Rebuild now"}));

        await user.click(await screen.findByRole("button", {name: "Run 1 step"}));
        expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({id: "backup"}));
        expect(api.RestoreSettings).not.toHaveBeenCalled();
        await emit.install({step: step("firefox", "Firefox"), status: "start"});
        await emit.install({step: step("firefox", "Firefox"), status: "ok"});
        await emit.done([]);
        expect(api.RestoreSettings).not.toHaveBeenCalled(); // still waiting for the dialog to be closed
        await user.click(await screen.findByRole("button", {name: "Close"}));

        await waitFor(() => expect(api.RestoreSettings).toHaveBeenCalledWith(["vscode"]));
        await waitFor(() => expect(api.RestoreFolders).toHaveBeenCalledWith(["Proyectos"], "D:\\Nuevo"));
        expect(await screen.findByText("Settings: 4 files restored and 2 editor extensions.")).toBeInTheDocument();
        expect(screen.getByText("Folders: 7 written, 0 already there, 0 left as they were.")).toBeInTheDocument();
    });

    it("still restores settings if the installation is cancelled", async () => {
        api.RestoreSettings.mockResolvedValue({restored: 4, unchanged: 0, backedUp: 0, extensions: 0, skipped: []});
        api.Plan.mockResolvedValue({steps: [step("firefox", "Firefox")], alreadyInstalled: [], needsAdmin: false});
        const user = await open();
        await user.click(screen.getByRole("checkbox", {name: "Proyectos"}));
        await user.click(screen.getByRole("button", {name: "Rebuild now"}));
        await user.click(await screen.findByRole("button", {name: "Cancel"}));
        await waitFor(() => expect(api.RestoreSettings).toHaveBeenCalled());
        expect(await screen.findByText("Apps: the installation was not run.")).toBeInTheDocument();
        expect(api.Apply).not.toHaveBeenCalled();
    });

    it("does not wait for an installation when there is nothing to install", async () => {
        api.RestoreSettings.mockResolvedValue({restored: 1, unchanged: 0, backedUp: 0, extensions: 0, skipped: []});
        api.Plan.mockResolvedValue({steps: [], alreadyInstalled: ["firefox"], needsAdmin: false});
        const user = await open();
        await user.click(screen.getByRole("checkbox", {name: "Proyectos"}));
        await user.click(screen.getByRole("button", {name: "Rebuild now"}));
        await waitFor(() => expect(api.RestoreSettings).toHaveBeenCalled());
    });

    it("asks where to put the folders before touching anything", async () => {
        const user = await open();
        await user.click(screen.getByRole("button", {name: "Rebuild now"}));
        expect(await screen.findByText("Choose where to put the folders.")).toBeInTheDocument();
        expect(api.RestoreSettings).not.toHaveBeenCalled();
        expect(api.Plan).not.toHaveBeenCalled();
    });

    it("reports a stage that fails without stopping the others", async () => {
        api.RestoreSettings.mockRejectedValue(new Error("access denied"));
        api.RestoreFolders.mockResolvedValue({written: 1, same: 0, kept: 0, skipped: [], dest: "D:\\N"});
        api.PickFolder.mockResolvedValue("D:\\N");
        api.Plan.mockResolvedValue({steps: [], alreadyInstalled: [], needsAdmin: false});
        const user = await open();
        await user.click(screen.getByRole("button", {name: "Choose a folder…"}));
        await user.click(screen.getByRole("button", {name: "Rebuild now"}));
        expect(await screen.findByText("access denied")).toBeInTheDocument();
        await waitFor(() => expect(api.RestoreFolders).toHaveBeenCalled());
    });
});

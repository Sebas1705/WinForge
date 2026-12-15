import {render, screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {beforeEach, describe, expect, it, vi} from "vitest";
import type {RestoreEntry, RestoreSummary} from "../api";
import App from "../App";
import {DICTS, KEYS} from "../lib/i18n";
import {restoreEn, restoreEs} from "../lib/i18n.restore";
import {api, resetApi} from "./apiMock";
import {makeState} from "./fixtures";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const STEPS = ["apps", "packages", "recipes", "settings", "winforge", "env", "features", "preferences", "tools", "repos", "manual"];

const summary = (done: Record<string, number> = {}, counts: Record<string, number> = {}): RestoreSummary => ({
    host: "PC-VIEJO", app: "v0.24.0", createdAt: "2026-12-01 10:00", sha: "abc", verified: true, hasProfile: true, hasInventory: true,
    steps: STEPS.map((id) => ({id, count: counts[id] ?? 1, done: done[id] ?? 0})),
});

const entry = (id: string, o: Partial<RestoreEntry> = {}): RestoreEntry => ({id, title: id, ticked: true, done: false, ...o});

const nav = () => within(screen.getByRole("navigation", {name: "Main menu"}));

/** Steps answer from a table; any step not listed has nothing to do. */
function serve(table: Record<string, RestoreEntry[]>) {
    api.RestorePreview.mockImplementation(async (step: string) => structuredClone(table[step] ?? []));
}

async function open(s: RestoreSummary = summary()) {
    api.PickRestoreCopy.mockResolvedValue("D:\\copy.zip");
    api.RestoreOpen.mockResolvedValue(s);
    api.BackupSets.mockResolvedValue([]);
    const user = userEvent.setup();
    render(<App/>);
    await screen.findByText(/catalog apps found/);
    await user.click(nav().getByRole("button", {name: /Settings backup/}));
    await user.click(await screen.findByRole("button", {name: "Rebuild from a backup"}));
    await user.click(screen.getByRole("button", {name: "Choose a copy…"}));
    await screen.findByText(/From PC-VIEJO/);
    return user;
}

beforeEach(() => {
    localStorage.setItem("winforge.tour", "1");
    resetApi(makeState({admin: true}));
    api.RestoreApply.mockResolvedValue({outcomes: []});
    api.RestoreRecord.mockResolvedValue(undefined);
    api.RestoreSetDest.mockResolvedValue(undefined);
    api.PickFolder.mockResolvedValue("D:\\Dest");
});

describe("the restore wizard", () => {
    it("shows the verified copy, where it is from, and the steps in order with their counts", async () => {
        serve({apps: [entry("a"), entry("b"), entry("c")]});
        await open(summary({}, {apps: 3, env: 2}));
        await screen.findByRole("checkbox", {name: "a"});
        expect(screen.getByText("Checked: nothing was altered or damaged.")).toBeInTheDocument();
        const rail = within(screen.getByRole("navigation", {name: "Steps"}));
        const buttons = rail.getAllByRole("button");
        expect(buttons).toHaveLength(11);
        expect(buttons[0]).toHaveTextContent("Apps");
        expect(buttons[0]).toHaveTextContent("0/3");
        expect(buttons[5]).toHaveTextContent("Variables and PATH");
        expect(buttons[7]).toHaveTextContent("Windows preferences");
        expect(buttons[10]).toHaveTextContent("Left to do by hand");
        expect(api.RestoreOpen).toHaveBeenCalledWith("D:\\copy.zip");
    });

    it("ticks what is offered, locks what is done or blocked, and marks what runs code", async () => {
        serve({
            settings: [
                entry("a", {title: "Editor settings", done: true}),
                entry("b", {title: "Shell profile", ticked: false, risk: "code"}),
                entry("c", {title: "Odd file", blocked: "refused: outside the folder"}),
                entry("d", {title: "Git config"}),
            ],
        });
        const user = await open(summary({}, {}));
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /App settings/}));
        const done = await screen.findByRole("checkbox", {name: "Editor settings"});
        expect(done).toBeChecked();
        expect(done).toBeDisabled();
        const blocked = screen.getByRole("checkbox", {name: "Odd file"});
        expect(blocked).toBeDisabled();
        expect(blocked).not.toBeChecked();
        expect(screen.getByText("refused: outside the folder")).toBeInTheDocument();
        expect(screen.getByRole("checkbox", {name: "Shell profile"})).not.toBeChecked();
        expect(screen.getByText("runs code")).toBeInTheDocument();
        expect(screen.getByRole("checkbox", {name: "Git config"})).toBeChecked();

        await user.click(screen.getByRole("button", {name: "Apply ticked"}));
        await waitFor(() => expect(api.RestoreApply).toHaveBeenCalledWith("settings", ["d"]));
    });

    it("shows a recipe's whole script as text and only approves it on the button", async () => {
        const script = "Write-Host '<img src=x onerror=alert(1)>'";
        serve({recipes: [entry("local-demo", {title: "local-demo", ticked: false, risk: "code", body: script})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Local recipes/}));
        await user.click(await screen.findByRole("button", {name: "Review the script"}));
        expect(document.querySelector(".script img")).toBeNull();
        expect(screen.getByText(script)).toBeInTheDocument();
        expect(api.RestoreApply).not.toHaveBeenCalled();
        api.RestoreApply.mockResolvedValue({outcomes: [{id: "local-demo", status: "done"}], profile: {id: "restore-recipes", name: "Restored recipes", recipes: ["local-demo"]}});
        api.Plan.mockResolvedValue({steps: [], alreadyInstalled: [], needsAdmin: false});
        await user.click(screen.getByRole("button", {name: "Approve and add"}));
        await waitFor(() => expect(api.RestoreApply).toHaveBeenCalledWith("recipes", ["local-demo"]));
        expect(screen.queryByRole("button", {name: "Apply ticked"})).not.toBeInTheDocument();
    });

    it("hands the apps to the install window and records nothing when it plans nothing to run", async () => {
        serve({apps: [entry("vlc", {title: "VLC"})]});
        const profile = {id: "restore-apps", name: "Restored apps", apps: [{id: "vlc"}]};
        api.RestoreApply.mockResolvedValue({outcomes: [], profile});
        api.Plan.mockResolvedValue({steps: [], alreadyInstalled: [], needsAdmin: false});
        const user = await open();
        await user.click(await screen.findByRole("button", {name: "Apply ticked"}));
        await waitFor(() => expect(api.Plan).toHaveBeenCalledWith(profile));
        expect(api.RestoreApply).toHaveBeenCalledWith("apps", ["vlc"]);
        expect(api.RestoreRecord).not.toHaveBeenCalled();
    });

    it("skips a step without applying anything", async () => {
        serve({apps: [entry("vlc", {title: "VLC"})], packages: [entry("Some.Pkg", {title: "Some.Pkg"})]});
        const user = await open();
        await screen.findByRole("checkbox", {name: "VLC"});
        await user.click(screen.getByRole("button", {name: "Skip"}));
        expect(await screen.findByRole("checkbox", {name: "Some.Pkg"})).toBeInTheDocument();
        expect(api.RestoreApply).not.toHaveBeenCalled();
    });

    it("continues at the first unfinished step when the copy is opened again", async () => {
        serve({packages: [entry("Some.Pkg", {title: "Some.Pkg"})]});
        await open(summary({apps: 1, packages: 0}, {}));
        expect(await screen.findByRole("checkbox", {name: "Some.Pkg"})).toBeInTheDocument();
        expect(screen.getByRole("heading", {level: 2, name: "2 · Other packages"})).toBeInTheDocument();
    });

    it("shows a failed item with its message and a retry for only that one", async () => {
        serve({tools: [entry("npm/a", {title: "a"}), entry("npm/b", {title: "b"})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Developer tools/}));
        await screen.findByRole("checkbox", {name: "a"});
        api.RestoreApply.mockResolvedValueOnce({outcomes: [
            {id: "npm/a", status: "pending"}, {id: "npm/a", status: "done"},
            {id: "npm/b", status: "pending"}, {id: "npm/b", status: "failed", detail: "exit 1"},
        ]});
        await user.click(screen.getByRole("button", {name: "Apply ticked"}));
        expect(await screen.findByText("Failed: exit 1")).toBeInTheDocument();
        api.RestoreApply.mockClear();
        await user.click(screen.getByRole("button", {name: "Retry"}));
        await waitFor(() => expect(api.RestoreApply).toHaveBeenCalledWith("tools", ["npm/b"]));
    });

    it("offers a restart as administrator when the features step needs it", async () => {
        serve({features: [entry("HypervisorPlatform", {title: "Hyper-V platform", risk: "admin"})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Windows features/}));
        await screen.findByRole("checkbox", {name: "Hyper-V platform"});
        expect(screen.getByText("needs administrator")).toBeInTheDocument();
        api.RestoreApply.mockResolvedValue({outcomes: [], needsAdmin: true});
        await user.click(screen.getByRole("button", {name: "Apply ticked"}));
        const restart = await screen.findByRole("button", {name: "Restart as administrator"});
        api.RestartAsAdmin.mockResolvedValue(undefined);
        await user.click(restart);
        expect(api.RestartAsAdmin).toHaveBeenCalled();
    });

    it("sends the chosen folder to the Go side and reads the step again", async () => {
        serve({repos: [entry("Org/Repo", {title: "Org/Repo", blocked: "choose a folder"})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Repositories/}));
        await screen.findByText("Org/Repo");
        await user.click(screen.getByRole("button", {name: "Choose a folder…"}));
        await waitFor(() => expect(api.RestoreSetDest).toHaveBeenCalledWith("repos", "D:\\Dest"));
        expect(await screen.findByText("D:\\Dest")).toBeInTheDocument();
        expect(api.RestorePreview.mock.calls.filter((c) => c[0] === "repos").length).toBeGreaterThanOrEqual(2);
    });

    it("lists the manual step without any tick or apply button", async () => {
        serve({manual: [entry("secret/API_TOKEN", {title: "Variable API_TOKEN", ticked: false, detail: "Its value is not in the copy: set it by hand."})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Left to do by hand/}));
        expect(await screen.findByText("Variable API_TOKEN")).toBeInTheDocument();
        expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
        expect(screen.queryByRole("button", {name: "Apply ticked"})).not.toBeInTheDocument();
    });

    it.each([
        ["en", "Windows preferences", /after you sign out/, "File name extensions"],
        ["es", "Preferencias de Windows", /al cerrar sesión/, "Extensiones de archivo"],
    ] as const)("names the preferences step and its entries in %s", async (lang, step, hint, title) => {
        serve({preferences: [entry("file-extensions", {detail: "HideFileExt = 0", previous: "1"})]});
        const user = await open();
        await user.click(within(screen.getByRole("navigation", {name: "Steps"})).getByRole("button", {name: /Windows preferences/}));
        if (lang === "es") {
            await user.click(screen.getByRole("button", {name: "Appearance and language"}));
            await user.click(within(screen.getByRole("dialog")).getByRole("button", {name: "Español"}));
            await user.keyboard("{Escape}");
        }
        expect(await screen.findByRole("heading", {name: `8 · ${step}`})).toBeInTheDocument();
        expect(screen.getByText(hint)).toBeInTheDocument();
        expect(await screen.findByRole("checkbox", {name: title})).toBeChecked();
        expect(screen.queryByText("file-extensions")).not.toBeInTheDocument();
    });

    it("keeps the open copy and the step when the page is left and visited again", async () => {
        serve({packages: [entry("Some.Pkg", {title: "Some.Pkg"})]});
        const user = await open(summary({apps: 1}));
        await screen.findByRole("checkbox", {name: "Some.Pkg"});
        await user.click(nav().getByRole("button", {name: /Home/}));
        await user.click(nav().getByRole("button", {name: /Settings backup/}));
        expect(await screen.findByRole("checkbox", {name: "Some.Pkg"})).toBeInTheDocument();
        expect(api.RestoreOpen).toHaveBeenCalledTimes(1);
    });
});

describe("the restore wizard's text and layout", () => {
    it("has every string in Spanish, with the same placeholders, and translated", () => {
        expect(Object.keys(restoreEs).sort()).toEqual(Object.keys(restoreEn).sort());
        for (const key of Object.keys(restoreEn) as (keyof typeof restoreEn)[]) {
            expect(KEYS as string[]).toContain(key);
            expect(DICTS.es[key]).toBeTruthy();
        }
        for (const key of ["restore.step.apps.hint", "restore.apply", "restore.admin"] as const) expect(restoreEs[key]).not.toBe(restoreEn[key]);
    });

    it("names every preference of the Go list in both languages", () => {
        const go = readFileSync(resolve(__dirname, "../../../internal/pccopy/preferences.go"), "utf8");
        const ids = [...go.matchAll(/^\t\{"([a-z0-9-]+)", \w+Key,/gm)].map((m) => m[1]);
        expect(ids).toHaveLength(17);
        const named = Object.keys(restoreEn).filter((k) => k.startsWith("restore.pref."));
        expect(named.sort()).toEqual(ids.map((id) => `restore.pref.${id}`).sort());
    });

    const css = readFileSync(resolve(__dirname, "../visual.css"), "utf8");
    const block = css.slice(css.indexOf("/* the restore wizard */"));

    it("stacks the rail above the step on a narrow window", () => {
        expect(block).toMatch(/@media \(max-width: 720px\)[^]*\.restore \{ grid-template-columns: 1fr; \}/);
    });

    it("uses only the theme's colour tokens, so it reads in light and dark", () => {
        expect(block).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/);
    });
});

import {render, screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, expect, it, vi} from "vitest";
import App from "../App";
import type {HubSettings} from "../lib/hub";
import {DEFAULTS, save} from "../lib/settings";
import Launcher from "../views/hub/Launcher";
import {api, emit, resetApi} from "./apiMock";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const settings: HubSettings = {enabled: false, hotkey: "Ctrl+Shift+Space", language: "en", theme: "dark", problem: ""};

beforeEach(() => {
    localStorage.setItem("winforge.tour", "1");
    save({...DEFAULTS, language: "en", theme: "dark"});
    resetApi();
    api.HubSettings.mockResolvedValue(settings);
});

it("opens from LaunchTarget and saves several edits and the group order together", async () => {
    api.LaunchTarget.mockResolvedValue("launcher");
    api.HubEditView.mockResolvedValue({
        groups: [
            {name: "Tools", apps: [{id: "hidden", name: "Reader", catalogId: "reader"}]},
            {name: "Games", apps: []},
        ],
        uncatalogued: [{id: "new", name: "Editor", catalogId: ""}],
        entries: {hidden: {name: "", group: "", hidden: true}},
        problem: "",
    });
    const user = userEvent.setup();
    render(<App/>);
    await screen.findByRole("heading", {name: "Launcher", level: 1});
    await user.click(await screen.findByRole("button", {name: "Move Games up"}));
    await user.type(screen.getByRole("textbox", {name: "Name for Editor"}), "My editor");
    await user.type(screen.getByRole("combobox", {name: "Group for Editor"}), "Tools");
    await user.click(screen.getByRole("checkbox", {name: "Hidden (Editor)"}));
    await user.click(screen.getByRole("checkbox", {name: "Hidden (Reader)"}));
    expect(api.HubSave).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", {name: "Save app and group changes"}));
    expect(api.HubSave).toHaveBeenCalledOnce();
    expect(api.HubSave).toHaveBeenCalledWith({
        new: {name: "My editor", group: "Tools", hidden: true},
        hidden: {name: "", group: "", hidden: false},
    }, ["Games", "Tools"]);
});

it("opens from the window event and offers import and the global shortcut setting", async () => {
    api.HubImportAvailable.mockResolvedValue(true);
    api.HubSetEnabled.mockImplementation(async (enabled: boolean) => {
        api.HubSettings.mockResolvedValue({...settings, enabled});
    });
    api.HubSetHotkey.mockRejectedValue("hotkey-taken");
    const user = userEvent.setup();
    render(<App/>);
    await waitFor(() => expect(api.HubSetPreferences).toHaveBeenCalledWith("en", "dark"));
    emit.launchTarget("launcher");
    expect(await screen.findByText(/VS Code and JetBrains IDEs/)).toBeInTheDocument();
    const toggle = screen.getByRole("checkbox", {name: /enable the launcher/i});
    await user.click(toggle);
    await waitFor(() => expect(toggle).toBeChecked());
    await user.click(toggle);
    await waitFor(() => expect(toggle).not.toBeChecked());
    expect(api.HubSetEnabled.mock.calls).toEqual([[true], [false]]);
    api.HubImportAvailable.mockResolvedValue(false);
    await user.click(await screen.findByRole("button", {name: "Import Start Menu groups"}));
    await waitFor(() => expect(screen.queryByRole("button", {name: "Import Start Menu groups"})).not.toBeInTheDocument());
    expect(api.HubImport).toHaveBeenCalledOnce();
    const hotkey = screen.getByRole("textbox", {name: "Global shortcut"});
    await user.clear(hotkey);
    await user.type(hotkey, "Alt+F8");
    await user.click(screen.getByRole("button", {name: "Save"}));
    expect(await screen.findByRole("alert")).toHaveTextContent("Another app is using the launcher shortcut.");
});

it("reloads language and theme from shared settings every time the launcher is shown", async () => {
    render(<Launcher/>);
    await screen.findByRole("textbox", {name: "Search apps"});
    api.HubSettings.mockResolvedValue({...settings, language: "es", theme: "light"});
    emit.hubShow();
    expect(await screen.findByRole("textbox", {name: "Buscar aplicaciones"})).toHaveFocus();
    expect(document.documentElement).toHaveAttribute("lang", "es");
    expect(document.documentElement).toHaveAttribute("data-theme", "light");
});

it("shares language and theme changes from Appearance settings", async () => {
    const user = userEvent.setup();
    render(<App/>);
    await user.click(screen.getByRole("button", {name: "Appearance and language"}));
    const dialog = within(screen.getByRole("dialog"));
    await user.click(dialog.getByRole("button", {name: "Light"}));
    await user.click(dialog.getByRole("button", {name: "Español"}));
    await waitFor(() => expect(api.HubSetPreferences).toHaveBeenLastCalledWith("es", "light"));
});

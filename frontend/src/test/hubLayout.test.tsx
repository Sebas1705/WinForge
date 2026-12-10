import {render, screen, waitFor} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, describe, expect, it, vi} from "vitest";
import {defaultLayout, gridColumns, type HubLayout} from "../lib/hub";
import {LauncherSetup} from "../views/LauncherSetup";
import Launcher from "../views/hub/Launcher";
import {api, resetApi} from "./apiMock";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const settings = (layout: Partial<HubLayout>) => ({
    enabled: false, hotkey: "Ctrl+Shift+Space", language: "en" as const, theme: "system" as const, problem: "",
    layout: {...defaultLayout, ...layout},
});

beforeEach(() => {
    resetApi();
    api.HubView.mockResolvedValue({groups: [{name: "Code", apps: [{id: "a", name: "Editor", catalogId: ""}]}], uncatalogued: []});
});

describe("launcher layout", () => {
    it("shows names and the bottom bar by default", async () => {
        api.HubSettings.mockResolvedValue(settings({}));
        render(<Launcher/>);
        expect((await screen.findByText("Editor")).className).toBe("");
        expect(screen.getByRole("contentinfo")).toBeInTheDocument();
    });

    it("hides names without losing them, hides the bar and sizes icons", async () => {
        api.HubSettings.mockResolvedValue(settings({hideNames: true, hideFooter: true, icons: "large"}));
        render(<Launcher/>);
        const app = await screen.findByRole("button", {name: "Editor"});
        await waitFor(() => expect(app).toHaveAttribute("title", "Editor"));
        expect(screen.queryByRole("contentinfo")).not.toBeInTheDocument();
        expect(app.closest("ul")!.style.getPropertyValue("--hub-icon")).toBe("48px");
    });

    it("asks for the chosen number of columns, but never more than fit", () => {
        expect(gridColumns(defaultLayout)).toBe("repeat(auto-fill, minmax(min(100%, 7.5rem), 1fr))");
        expect(gridColumns({...defaultLayout, columns: 4})).toBe("repeat(auto-fill, minmax(min(100%, max(5rem, (100% - 24px) / 4)), 1fr))");
        expect(gridColumns({...defaultLayout, hideNames: true})).toContain("56px");
    });

    it("saves each change from the Launcher page", async () => {
        api.HubSettings.mockResolvedValue(settings({}));
        const user = userEvent.setup();
        render(<LauncherSetup/>);
        const size = await screen.findByRole("combobox", {name: "Window size"});
        await waitFor(() => expect(size).toBeEnabled());
        await user.selectOptions(size, "large");
        expect(api.HubSetLayout).toHaveBeenLastCalledWith({...defaultLayout, window: "large"});
        await waitFor(() => expect(size).toBeEnabled());
        await user.click(screen.getByRole("checkbox", {name: "Show app names"}));
        expect(api.HubSetLayout).toHaveBeenLastCalledWith({...defaultLayout, hideNames: true});
    });
});

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import TlsPolicy from "./TlsPolicy";

const { get, put } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }));
vi.mock("src/api/backend/base", () => ({ get, put }));
vi.mock("src/locale", () => ({
	T: ({ id }: { id: string }) => id,
	intl: { formatMessage: ({ id }: { id: string }) => id },
}));
vi.mock("src/notifications", () => ({ showObjectSuccess: vi.fn() }));
vi.mock("src/components", () => ({
	Loading: () => null,
	Button: ({ children, disabled }: { children: ReactNode; disabled: boolean }) => (
		<button type="submit" disabled={disabled}>
			{children}
		</button>
	),
}));

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
});

it("forces TLS 1.3 when hybrid post-quantum key exchange is required and saves the policy", async () => {
	get.mockResolvedValue({ minimumVersion: "TLSv1.2", keyExchange: "auto" });
	put.mockResolvedValue({ minimumVersion: "TLSv1.3", keyExchange: "hybrid-required" });
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	render(
		<QueryClientProvider client={client}>
			<TlsPolicy />
		</QueryClientProvider>,
	);
	const group = await screen.findByLabelText("settings.tls.key-exchange");
	const version = screen.getByLabelText("settings.tls.minimum-version");
	expect(version).toHaveValue("TLSv1.2");
	fireEvent.change(group, { target: { value: "hybrid-required" } });
	expect(version).toHaveValue("TLSv1.3");
	expect(version).toBeDisabled();
	expect(screen.getByText("settings.tls.required-warning")).toBeVisible();
	fireEvent.click(screen.getByRole("button", { name: "save" }));
	await waitFor(() =>
		expect(put).toHaveBeenCalledWith({
			url: "/settings/tls",
			data: { minimumVersion: "TLSv1.3", keyExchange: "hybrid-required" },
		}),
	);
	await waitFor(() => expect(screen.getByRole("button", { name: "save" })).toBeDisabled());
});

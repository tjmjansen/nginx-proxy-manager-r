import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Alert, Form } from "react-bootstrap";
import * as api from "src/api/backend/base";
import { Button, Loading } from "src/components";
import { intl, T } from "src/locale";
import { showObjectSuccess } from "src/notifications";

type Policy = { minimumVersion: "TLSv1.2" | "TLSv1.3"; keyExchange: "auto" | "classical" | "hybrid-required" };
const endpoint = { url: "/settings/tls" };
const queryKey = ["setting", "tls"];

export default function TlsPolicy() {
	const client = useQueryClient();
	const [draft, setDraft] = useState<Policy | null>(null);
	const { data, isLoading, error } = useQuery<Policy>({ queryKey, queryFn: () => api.get(endpoint) });
	const update = useMutation({
		mutationFn: (policy: Policy) => api.put({ ...endpoint, data: policy }),
		onSuccess: (saved: Policy) => {
			client.setQueryData(queryKey, saved);
			setDraft(null);
			showObjectSuccess("setting", "saved");
		},
	});
	const values = draft ?? data;
	return (
		<Form
			onSubmit={(event) => {
				event.preventDefault();
				if (draft && !update.isPending) update.mutate(draft);
			}}
		>
			<div className="card-body">
				{isLoading && <Loading noLogo />}
				{(error || update.error) && <Alert variant="danger">{(error ?? update.error)?.message}</Alert>}
				{values && (
					<>
						<p className="text-secondary">
							<T id="settings.tls.scope" />
						</p>
						<Form.Group className="mb-3" controlId="tls-minimum-version">
							<Form.Label>
								<T id="settings.tls.minimum-version" />
							</Form.Label>
							<Form.Select
								value={values.minimumVersion}
								disabled={update.isPending || values.keyExchange === "hybrid-required"}
								onChange={(event) =>
									setDraft({
										...values,
										minimumVersion: event.target.value as Policy["minimumVersion"],
									})
								}
							>
								<option value="TLSv1.2">TLS 1.2 / TLS 1.3</option>
								<option value="TLSv1.3">TLS 1.3</option>
							</Form.Select>
						</Form.Group>
						<Form.Group className="mb-3" controlId="tls-key-exchange">
							<Form.Label>
								<T id="settings.tls.key-exchange" />
							</Form.Label>
							<Form.Select
								value={values.keyExchange}
								disabled={update.isPending}
								onChange={(event) => {
									const keyExchange = event.target.value as Policy["keyExchange"];
									setDraft({
										...values,
										keyExchange,
										minimumVersion:
											keyExchange === "hybrid-required" ? "TLSv1.3" : values.minimumVersion,
									});
								}}
							>
								<option value="auto">{intl.formatMessage({ id: "settings.tls.auto" })}</option>
								<option value="classical">
									{intl.formatMessage({ id: "settings.tls.classical" })}
								</option>
								<option value="hybrid-required">
									{intl.formatMessage({ id: "settings.tls.required" })}
								</option>
							</Form.Select>
							<Form.Text>
								<T id="settings.tls.auto-description" />
							</Form.Text>
						</Form.Group>
						{(values.minimumVersion === "TLSv1.3" || values.keyExchange === "hybrid-required") && (
							<Alert variant="warning">
								<T
									id={
										values.keyExchange === "hybrid-required"
											? "settings.tls.required-warning"
											: "settings.tls.version-warning"
									}
								/>
							</Alert>
						)}
					</>
				)}
			</div>
			{values && (
				<div className="card-footer bg-transparent d-flex justify-content-end">
					<Button
						type="submit"
						actionType="primary"
						isLoading={update.isPending}
						disabled={!draft || update.isPending}
					>
						<T id="save" />
					</Button>
				</div>
			)}
		</Form>
	);
}

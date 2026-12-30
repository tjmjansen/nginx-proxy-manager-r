# Uitgesteld: post-quantum cryptografie (PQC)

Status: geannuleerd als actieve ontwikkeling; opnieuw beoordelen nadat de migratie naar NPM v3 stabiel is. Geen PQC-specifieke code, instellingen of schema-uitbreidingen meenemen naar de v3-branch.

## Doel

Onderzoek en introduceer optionele hybride post-quantum TLS voor inkomende verbindingen en voor HTTPS-verbindingen van Nginx naar upstream-services. Onderzoek daarnaast de ondersteuning van zelf aangeleverde post-quantum certificaten. Houd deze trajecten gescheiden: hybride sleuteluitwisseling maakt een klassiek ondertekend certificaat niet post-quantum.

## Eerder onderzocht

- TLS 1.3 met de hybride groep `X25519MLKEM768`. In een eerdere lokale proef werd deze groep onderhandeld; een client zonder de vereiste groep of TLS 1.3 kon geen verbinding maken in de strikte modus.
- Globale TLS-policy voor HTTP- en streamverkeer, minimale TLS-versie en keuze tussen automatische, klassieke en verplichte hybride sleuteluitwisseling.
- Globale upstream-TLS-policy en een admin-only override per proxyhost (`inherit`, `auto`, `tls13`, `classical`, `hybrid-required`).
- Synchronisatie van TLS-policies met NPM-Sync en behoud van standaardinstellingen bij ontbreken van de configuratie.
- Upload en weergave van custom certificaten met ML-DSA-44, ML-DSA-65 en ML-DSA-87; gecontroleerde OpenSSL-validatie van certificaat en private key.
- De eerste implementatie in de v2-backend staat in commit `59744ff2`; de verdere, ongecommitteerde uitwerking wordt niet geporteerd.

## Herstart op v3

1. Verifieer de nginx- en OpenSSL-versies en ondersteunde TLS-groepen in de werkelijke v3-image voor AMD64 en ARM64. Voeg geen cryptografieprovider of OS-package toe zonder aangetoonde noodzaak.
2. Ontwerp een optionele Go-service met strikt gevalideerde enums, admin-only wijzigingen, atomische configuratiebestanden, `nginx -t`, reload en rollback. Behoud compatibele standaardwaarden; geen stille downgrade van een verplichte hybride policy.
3. Behandel inkomende TLS (ook admin en streams) en uitgaande HTTPS afzonderlijk. Test ook overerving, custom locations, load balancing, SNI en upstream-certificaatverificatie.
4. Voeg pas na goedgekeurd ontwerp de API-schema's, vertaalde frontend-instellingen en synchronisatie toe. Voorkom dat gebruikers ongecontroleerde nginx-directives kunnen injecteren.
5. Onderzoek de huidige Go `crypto/x509`- en OpenSSL-ondersteuning voor ML-DSA. Indien nodig: veilige, begrensde OpenSSL-subprocessen voor key matching en inspectie, zonder interactieve passphrase-prompts of logging van sleutelmaterialen. Geen claim over publieke ACME/PQC-uitgifte zonder bevestiging door de CA.
6. Documenteer migratie van oude optionele policybestanden (`/data/nginx/tls-policy.conf`, `/data/nginx/upstream-tls-policy.conf`) en metadata (`upstream_tls_policy`, `public_key_algorithm`). Tijdens de v3-migratie blijven deze experimentele opties inactief; bestaande data niet stilzwijgend verwijderen.

## Acceptatiecriteria

- Standaard TLS blijft werken voor bestaande clients en hosts; bij verplichte hybride policy falen klassieke en TLS 1.2-handshakes zoals bedoeld.
- Uitgaande TLS-policy werkt onafhankelijk van de inkomende verbinding en is aantoonbaar getest tegen een gecontroleerde backend.
- Ongeldige instellingen, sleutel/certificaat-mismatch en ongeldige of versleutelde sleutels worden veilig afgewezen; tijdelijke bestanden worden opgeruimd.
- SMTP, NPM-Sync, HA-failover en reguliere RSA/ECDSA-certificaten blijven werken.
- Tests van rendering, rechten, schema's, rollback en echte OpenSSL-handshakes slagen; compatibiliteit en beperkingen worden gedocumenteerd.

import i18next from "i18next";

export {getPricingUrl, PricingUrl} from "@/lib/setting";

export function useEdition(): string | null {
  return "Community";
}

export function useLicenseFeatures(): string[] {
  return [];
}

export function useFeatureMissing(featureKey: string, edition = "Commercial"): boolean {
  return edition !== "Community";
}

export function getEditionText(edition: string) {
  if (edition === "Enterprise") {
    return i18next.t("system:Enterprise edition");
  }
  if (edition === "Commercial") {
    return i18next.t("system:Commercial edition");
  }
  return i18next.t("system:Community edition");
}

/** Tells that a setting is unavailable in this Community-only build. */
export function EditionNotice({edition = "Commercial", message}: {edition?: string; message?: string}) {
  if (edition === "Community") {
    return null;
  }
  return (
    <p className="mt-1.5 text-xs text-warning">
      {message ?? "This feature is not available in this Community-only build."}
    </p>
  );
}

export function LicenseBanner() {
  return null;
}

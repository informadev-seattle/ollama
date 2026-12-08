import { AppSidebar } from "@/components/AppSidebar";
import { ConnectAppsScreen } from "@/components/Onboarding";
import { SidebarLayout } from "@/components/layout/layout";
import { useSettings } from "@/hooks/useSettings";
import { createFileRoute } from "@tanstack/react-router";
import { useEffect } from "react";

export const Route = createFileRoute("/connect")({
  component: ConnectRoute,
});

function ConnectRoute() {
  const { settingsData, setSettings } = useSettings();

  useEffect(() => {
    if (!settingsData) {
      return;
    }

    if (settingsData.LastHomeView === "apps") {
      return;
    }

    setSettings({ LastHomeView: "apps" }).catch(() => {
      // Best effort persistence for home view preference.
    });
  }, [settingsData, setSettings]);

  return (
    <SidebarLayout title="Apps" sidebar={<AppSidebar current="apps" />}>
      <ConnectAppsScreen />
    </SidebarLayout>
  );
}

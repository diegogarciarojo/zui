/// <reference types="vite/client" />

// The Go panel injects these into the HTML at runtime (internal names kept from 3x-ui).
interface Window {
  X_UI_BASE_PATH?: string;
  X_UI_CUR_VER?: string;
  X_UI_DB_TYPE?: string;
}
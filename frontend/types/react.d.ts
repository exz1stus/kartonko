import "react";

declare module "react" {
    interface InputHTMLAttributes<T> {
        /** Pick a folder instead of files. Missing in React's own types. */
        webkitdirectory?: T extends HTMLInputElement ? "" : never;
    }
}

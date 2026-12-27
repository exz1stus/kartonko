"use client";
import React, { useState } from "react";
import useHeldKeys from "@/hooks/useHeldKeys";

interface Props {
    tag: string;
    removeTag?: (tag: string) => void;
    className?: string;
}

const TagElement: React.FC<Props> = ({ tag, removeTag, className }) => {
    const [hovered, setHovered] = useState(false);

    const interactive = removeTag !== undefined;
    const deleteKeyPressed = useHeldKeys((held) => interactive && held.command);

    const handleOnClick = () => {
        if (deleteKeyPressed) {
            removeTag?.(tag);
        }
    };

    return (
        <div
            className={`flex items-center px-3 rounded-full text-lg transition
            ${deleteKeyPressed ? "shake" : "hover:"}
            ${deleteKeyPressed && hovered ? "line-through text-red-500" : ""}
            ${interactive ? "cursor-pointer" : ""}
            ${className}`}
            data-removable-tag={interactive || undefined}
            onMouseOver={() => {
                if (!hovered) setHovered(true);
            }}
            onMouseLeave={() => setHovered(false)}
            onClick={handleOnClick}
        >
            {tag}
        </div>
    );
};

export default TagElement;

//! Iridium's mark and outline icons on a 24 point grid.
use rune::Icon;

pub static MARK: Icon = Icon::svg("MARK", include_str!("../../web/mark.svg"));

macro_rules! path {
    ($name:ident,$d:literal) => {
        pub static $name:Icon=Icon{name:stringify!($name),view:24.,body:concat!(r#"<path fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" d=""#,$d,r#""/>"#)};
    }
}
path!(
    MAIL,
    "M4 5H20Q22 5 22 7V17Q22 19 20 19H4Q2 19 2 17V7Q2 5 4 5ZM3 6L12 13L21 6"
);
path!(
    CALENDAR,
    "M5 5H19Q21 5 21 7V19Q21 21 19 21H5Q3 21 3 19V7Q3 5 5 5ZM3 10H21M7 3V7M17 3V7"
);
path!(MENU, "M4 6H20M4 12H20M4 18H20");
path!(
    VIDEO,
    "M4 5H14Q16 5 16 7V17Q16 19 14 19H4Q2 19 2 17V7Q2 5 4 5M16 10L22 6V18L16 14"
);
path!(
    PIN,
    "M12 22Q4 13 4 9A8 8 0 1 1 20 9Q20 13 12 22M15 9A3 3 0 1 1 9 9A3 3 0 1 1 15 9"
);
path!(
    LINK,
    "M9 7H7A5 5 0 0 0 7 17H9M15 7H17A5 5 0 0 1 17 17H15M8 12H16"
);
path!(
    SEARCH,
    "M18 10A7.5 7.5 0 1 1 3 10A7.5 7.5 0 1 1 18 10M16 16L21 21"
);
path!(
    COMPOSE,
    "M12 5H6Q3 5 3 8V18Q3 21 6 21H16Q19 21 19 18V13M9 15L10 11L19 2L22 5L13 14ZM16 5L19 8"
);
path!(CHECK, "M4 12L9 17L20 6");
path!(ARCHIVE, "M3 4H21V8H3ZM5 8V20H19V8M10 12H14");
path!(
    CLOCK,
    "M12 3Q21 3 21 12Q21 21 12 21Q3 21 3 12Q3 3 12 3ZM12 7V12L16 14"
);
path!(BOLT, "M14 2L4 14H11L10 22L20 10H13Z");
path!(STAR, "M12 2L15 8L22 9L17 14L18 21L12 18L6 21L7 14L2 9L9 8Z");
path!(
    CLIP,
    "M20 11L11 20Q7 24 3 20Q-1 16 3 12L13 2Q16 -1 19 2Q22 5 19 8L9 18Q7 20 5 18Q4 16 6 14L15 5"
);
path!(BACK, "M20 12H4M11 5L4 12L11 19");
path!(CLOSE, "M5 5L19 19M19 5L5 19");
path!(UP, "M5 15L12 8L19 15");
path!(DOWN, "M5 9L12 16L19 9");
path!(
    DOWNLOAD,
    "M12 3V15M7 10L12 15L17 10M4 15V19Q4 21 6 21H18Q20 21 20 19V15"
);
path!(LEFT, "M15 5L8 12L15 19");
path!(RIGHT, "M9 5L16 12L9 19");
path!(PLUS, "M4 12H20M12 4V20");
path!(MINUS, "M4 12H20");
path!(
    FIT_WIDTH,
    "M3 4V20M21 4V20M6 12H18M9 9L6 12L9 15M15 9L18 12L15 15"
);
path!(
    FIT_PAGE,
    "M3 8V3H8M16 3H21V8M21 16V21H16M8 21H3V16M8 6H16V18H8Z"
);
path!(BIN, "M4 6H20M9 6V3H15V6M6 6L7 21H17L18 6M10 10V17M14 10V17");
path!(
    BRACES,
    "M9 3Q6 3 6 6V9Q6 12 3 12Q6 12 6 15V18Q6 21 9 21M15 3Q18 3 18 6V9Q18 12 21 12Q18 12 18 15V18Q18 21 15 21"
);
path!(REPLY, "M10 5L3 12L10 19V14Q17 13 21 19Q21 9 10 9Z");
// Tabler Icons, arrow-back-up, arrow-back-up-double and arrow-forward-up.
// https://github.com/tabler/tabler-icons (MIT, see tabler-license.txt).
path!(BACK_UP, "M9 14l-4 -4l4 -4M5 10h11a4 4 0 1 1 0 8h-1");
path!(
    BACK_UP_DOUBLE,
    "M13 14l-4 -4l4 -4M8 14l-4 -4l4 -4M9 10h7a4 4 0 1 1 0 8h-1"
);
path!(FORWARD_UP, "M15 14l4 -4l-4 -4M19 10h-11a4 4 0 1 0 0 8h1");
path!(
    HELP,
    "M12 2A10 10 0 1 0 12 22A10 10 0 1 0 12 2M9 9C9 5 15 5 15 9C15 12 12 11 12 14M12 17H12.2"
);
path!(
    GEAR,
    "M10 2H14L15 5L17 6L20 5L22 9L20 11V13L22 15L20 19L17 18L15 19L14 22H10L9 19L7 18L4 19L2 15L4 13V11L2 9L4 5L7 6L9 5ZM12 8.5A3.5 3.5 0 1 0 12 15.5A3.5 3.5 0 1 0 12 8.5"
);
path!(
    USER,
    "M16 8A4 4 0 1 1 8 8A4 4 0 1 1 16 8M4 21Q4 15 12 15Q20 15 20 21"
);
path!(
    PANEL,
    "M4 4H20Q21 4 21 5V19Q21 20 20 20H4Q3 20 3 19V5Q3 4 4 4ZM14 4V20"
);
path!(
    EYE,
    "M2 12Q12 -2 22 12Q12 26 2 12ZM15 12A3 3 0 1 1 9 12A3 3 0 1 1 15 12"
);
path!(
    SPARKLE,
    "M12 1L15 9L23 12L15 15L12 23L9 15L1 12L9 9ZM12 8V16M8 12H16"
);

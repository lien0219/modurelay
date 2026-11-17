export const AMBIENT_SHAPE_IDS = [
  'ai',
  'modurelay',
  'lion',
  'tiger',
  'leopard',
  'elephant',
  'eagle'
] as const

export type AmbientShapeId = (typeof AMBIENT_SHAPE_IDS)[number]

export interface AmbientShapePath {
  d: string
  /** Sampling emphasis; multiply arc length by this value before allocating points. */
  weight?: number
}

export interface AmbientShapeDefinition {
  id: AmbientShapeId
  viewBox: { x: number; y: number; width: number; height: number }
  /** Tight bounds of the path centerlines, excluding the eventual stroke width. */
  bounds: { x: number; y: number; width: number; height: number }
  paths: AmbientShapePath[]
}

/**
 * Original monoline lettering and animal drawings for the home particle field.
 * Absolute M/L/C/Q/Z commands keep one-time flattening independent of SVG DOM,
 * fonts, external assets, and display resolution. Paths intentionally remain
 * separate so small identifying features can retain their own sample budget.
 */
export const AMBIENT_SHAPE_PATHS: Record<AmbientShapeId, AmbientShapeDefinition> = {
  ai: {
    id: 'ai',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: { x: 180, y: 160, width: 640, height: 380 },
    paths: [
      { d: 'M180 540 L340 160 L500 540', weight: 1.1 },
      { d: 'M240 400 L440 400' },
      { d: 'M610 160 L820 160' },
      { d: 'M715 160 L715 540', weight: 1.1 },
      { d: 'M610 540 L820 540' }
    ]
  },
  modurelay: {
    id: 'modurelay',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: { x: 70, y: 225, width: 859, height: 310 },
    paths: [
      // Bespoke lowercase m / o / d / u / r / e / l / a / y.
      { d: 'M70 475 L70 315 M70 355 C70 305 125 305 125 355 L125 475 M125 355 C125 305 180 305 180 355 L180 475' },
      { d: 'M283 395 C283 445 270 475 245.5 475 C221 475 208 445 208 395 C208 345 221 315 245.5 315 C270 315 283 345 283 395 Z' },
      { d: 'M386 225 L386 475 M386 395 C386 345 373 315 348.5 315 C324 315 311 345 311 395 C311 445 324 475 348.5 475 C373 475 386 445 386 395' },
      { d: 'M414 315 L414 410 Q414 475 451.5 475 Q489 475 489 410 L489 315' },
      { d: 'M517 475 L517 315 M517 365 C517 320 542 307 567 320' },
      { d: 'M595 395 L670 395 C670 345 655 315 632.5 315 C610 315 595 350 595 395 C595 447 612 475 638 475 Q657 475 670 454' },
      { d: 'M698 225 L698 445 Q698 475 718 475' },
      { d: 'M821 315 L821 475 M821 395 C821 345 808 315 783.5 315 C759 315 746 345 746 395 C746 445 759 475 783.5 475 C808 475 821 445 821 395' },
      { d: 'M849 315 L889 440 L929 315 M889 440 Q879 500 849 535' }
    ]
  },
  lion: {
    id: 'lion',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: { x: 220, y: 70, width: 560, height: 563 },
    paths: [
      // Broad, pointed mane and a smaller, rounded face remain distinct at 240 dots.
      { d: 'M500 70 L548 108 L605 92 L629 140 L686 146 L697 196 L746 226 L733 276 L780 325 L757 375 L779 430 L740 466 L735 524 L680 538 L654 590 L601 584 L560 633 L500 615 L440 633 L399 584 L346 590 L320 538 L265 524 L260 466 L221 430 L243 375 L220 325 L267 276 L254 226 L303 196 L314 146 L371 140 L395 92 L452 108 Z', weight: 1.15 },
      { d: 'M360 215 Q315 285 335 375 Q344 470 420 522 Q450 560 500 567 Q550 560 580 522 Q656 470 665 375 Q685 285 640 215 Q580 185 500 205 Q420 185 360 215 Z', weight: 1.1 },
      { d: 'M348 260 C286 229 298 164 346 171 Q377 175 390 209', weight: 1.1 },
      { d: 'M652 260 C714 229 702 164 654 171 Q623 175 610 209', weight: 1.1 },
      { d: 'M327 227 Q317 197 342 191 L367 214' },
      { d: 'M673 227 Q683 197 658 191 L633 214' },
      { d: 'M365 328 Q402 309 440 334 Q403 350 365 328 Z', weight: 1.5 },
      { d: 'M635 328 Q598 309 560 334 Q597 350 635 328 Z', weight: 1.5 },
      { d: 'M462 403 Q500 388 538 403 L512 438 Q500 450 488 438 Z', weight: 1.4 },
      { d: 'M500 445 L500 479 M435 443 Q443 495 500 479 Q557 495 565 443', weight: 1.2 },
      { d: 'M455 516 Q500 540 545 516' },
      { d: 'M375 383 Q388 418 416 427 M625 383 Q612 418 584 427' },
      { d: 'M309 305 L290 347 L306 389 M691 305 L710 347 L694 389', weight: 0.8 },
      { d: 'M349 461 L338 497 L375 513 M651 461 L662 497 L625 513', weight: 0.8 },
      { d: 'M423 552 L454 582 L500 577 L546 582 L577 552', weight: 0.8 }
    ]
  },
  tiger: {
    id: 'tiger',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: {
      x: 262.258064516129,
      y: 115.46743121553,
      width: 475.483870967742,
      height: 510.03256878447
    },
    paths: [
      { d: 'M318 235 C270 220 253 179 267 140 C277 103 334 108 369 154 C408 131 453 120 500 120 C547 120 592 131 631 154 C666 108 723 103 733 140 C747 179 730 220 682 235 C720 290 731 357 714 415 C695 497 640 565 569 605 Q500 646 431 605 C360 565 305 497 286 415 C269 357 280 290 318 235 Z', weight: 1.15 },
      { d: 'M306 203 Q281 163 306 145 Q330 138 351 179 M694 203 Q719 163 694 145 Q670 138 649 179' },
      { d: 'M333 327 Q382 301 431 326 Q381 350 333 327 Z', weight: 1.4 },
      { d: 'M667 327 Q618 301 569 326 Q619 350 667 327 Z', weight: 1.4 },
      { d: 'M456 426 Q500 411 544 426 L514 461 Q500 477 486 461 Z', weight: 1.4 },
      { d: 'M459 345 Q448 383 458 411 M541 345 Q552 383 542 411' },
      { d: 'M500 468 L500 494 M424 466 C427 519 468 527 500 494 C532 527 573 519 576 466', weight: 1.15 },
      { d: 'M451 552 Q500 578 549 552' },
      // A central forehead spear and three cheek stripes distinguish the tiger.
      { d: 'M500 151 L477 208 L500 252 L523 208 Z', weight: 1.25 },
      { d: 'M398 177 L434 215 L458 271 L407 243 L377 205', weight: 1.1 },
      { d: 'M602 177 L566 215 L542 271 L593 243 L623 205', weight: 1.1 },
      { d: 'M293 278 L349 292 L380 318 L325 308', weight: 1.1 },
      { d: 'M707 278 L651 292 L620 318 L675 308', weight: 1.1 },
      { d: 'M286 370 L347 377 L378 404 L314 399', weight: 1.1 },
      { d: 'M714 370 L653 377 L622 404 L686 399', weight: 1.1 },
      { d: 'M306 447 L360 446 L390 472 L331 480', weight: 1.1 },
      { d: 'M694 447 L640 446 L610 472 L669 480', weight: 1.1 }
    ]
  },
  leopard: {
    id: 'leopard',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: {
      x: 272.872795451067,
      y: 121.668839776692,
      width: 454.254409097866,
      height: 497.831160223308
    },
    paths: [
      { d: 'M316 230 C275 220 263 180 281 146 C300 112 349 113 378 153 C416 129 456 122 500 122 C544 122 584 129 622 153 C651 113 700 112 719 146 C737 180 725 220 684 230 C716 286 726 355 708 418 C686 497 633 560 564 601 Q500 638 436 601 C367 560 314 497 292 418 C274 355 284 286 316 230 Z', weight: 1.15 },
      { d: 'M307 204 C288 183 293 151 318 147 Q340 146 355 174 M693 204 C712 183 707 151 682 147 Q660 146 645 174' },
      { d: 'M350 326 Q386 306 426 329 Q388 348 350 326 Z', weight: 1.45 },
      { d: 'M650 326 Q614 306 574 329 Q612 348 650 326 Z', weight: 1.45 },
      { d: 'M460 421 Q500 406 540 421 L513 454 Q500 468 487 454 Z', weight: 1.45 },
      { d: 'M500 459 L500 486 M428 461 Q449 514 500 486 Q551 514 572 461', weight: 1.2 },
      { d: 'M454 542 Q500 568 546 542' },
      { d: 'M421 475 L370 463 M422 490 L370 496 M579 475 L630 463 M578 490 L630 496', weight: 0.85 },
      // Seven compact rosettes: fewer, larger marks read better than tiny spots.
      { d: 'M483 166 L500 154 L517 166 L512 188 L488 188 Z', weight: 1.35 },
      { d: 'M399 181 L420 170 L440 183 L433 205 L410 208 Z', weight: 1.35 },
      { d: 'M601 181 L580 170 L560 183 L567 205 L590 208 Z', weight: 1.35 },
      { d: 'M319 275 L338 263 L356 277 L349 301 L326 303 Z', weight: 1.35 },
      { d: 'M681 275 L662 263 L644 277 L651 301 L674 303 Z', weight: 1.35 },
      { d: 'M311 395 L331 385 L347 399 L342 419 L321 421 Z', weight: 1.35 },
      { d: 'M689 395 L669 385 L653 399 L658 419 L679 421 Z', weight: 1.35 }
    ]
  },
  elephant: {
    id: 'elephant',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: {
      x: 131,
      y: 146.042679906788,
      width: 772.140689232102,
      height: 459.957320093212
    },
    paths: [
      // Side profile: two grounded legs, a broad ear, tusk, and a curled long trunk.
      { d: 'M235 455 C178 409 175 315 223 242 C276 162 387 135 500 150 C569 145 615 164 651 202 C670 164 706 148 742 161 C791 178 809 218 808 266 C827 302 831 349 828 397 L826 503 C824 552 852 568 870 544 C891 523 887 484 877 458 C895 460 907 485 902 516 C899 569 865 604 829 587 C800 574 792 547 791 511 L790 356 C766 383 744 393 720 396 C698 433 669 460 632 475 L623 606 L549 606 L538 487 L377 487 L361 606 L287 606 L278 477 Q252 470 235 455 Z', weight: 1.2 },
      { d: 'M653 207 C597 189 568 227 577 292 C581 344 620 406 665 410 C697 376 706 320 691 263 Q682 222 653 207 Z', weight: 1.25 },
      { d: 'M747 337 Q795 363 844 334 Q812 391 769 379', weight: 1.35 },
      { d: 'M749 251 Q762 238 775 251 Q762 261 749 251 Z', weight: 1.5 },
      { d: 'M745 229 Q764 219 781 231' },
      { d: 'M277 337 Q251 394 278 477 M632 475 L661 419' },
      { d: 'M218 268 Q166 250 147 294 L143 339 L131 367 L149 360 L143 339', weight: 1.1 },
      { d: 'M290 580 L363 580 M550 580 L623 580' },
      { d: 'M801 423 L825 423 M802 448 L826 448', weight: 0.8 }
    ]
  },
  eagle: {
    id: 'eagle',
    viewBox: { x: 0, y: 0, width: 1000, height: 700 },
    bounds: { x: 71.740740740741, y: 82, width: 856.518518518519, height: 536 },
    paths: [
      // Five long primary feathers on each wing create a clear spread-wing silhouette.
      { d: 'M478 280 C431 202 366 149 279 120 L118 82 Q104 84 116 99 L228 190', weight: 1.25 },
      { d: 'M228 190 L95 146 Q81 147 98 159 L212 247', weight: 1.25 },
      { d: 'M212 247 L78 199 Q65 203 79 219 L214 304', weight: 1.25 },
      { d: 'M214 304 L85 268 Q72 274 87 290 L246 368', weight: 1.25 },
      { d: 'M246 368 L133 340 Q119 344 138 361 L307 426 C365 452 420 432 467 383 L478 280', weight: 1.25 },
      { d: 'M522 280 C569 202 634 149 721 120 L882 82 Q896 84 884 99 L772 190', weight: 1.25 },
      { d: 'M772 190 L905 146 Q919 147 902 159 L788 247', weight: 1.25 },
      { d: 'M788 247 L922 199 Q935 203 921 219 L786 304', weight: 1.25 },
      { d: 'M786 304 L915 268 Q928 274 913 290 L754 368', weight: 1.25 },
      { d: 'M754 368 L867 340 Q881 344 862 361 L693 426 C635 452 580 432 533 383 L522 280', weight: 1.25 },
      { d: 'M478 274 C461 302 452 345 465 387 L480 453 Q500 476 520 453 L535 387 C548 345 539 302 522 274', weight: 1.1 },
      { d: 'M475 277 C459 249 461 215 480 195 C499 174 533 178 542 201 L576 214 L591 236 L558 231 Q551 252 535 250 L522 277', weight: 1.35 },
      { d: 'M510 207 L523 207 M558 231 L551 220', weight: 1.5 },
      { d: 'M478 280 Q500 297 522 277' },
      { d: 'M480 453 L438 589 L476 574 L500 618 L524 574 L562 589 L520 453', weight: 1.1 },
      { d: 'M459 321 Q350 299 264 234', weight: 0.6 },
      { d: 'M461 351 Q357 371 291 350', weight: 0.6 },
      { d: 'M541 321 Q650 299 736 234', weight: 0.6 },
      { d: 'M539 351 Q643 371 709 350', weight: 0.6 },
      { d: 'M482 452 L470 480 L453 487 M470 480 L481 493 M518 452 L530 480 L547 487 M530 480 L519 493', weight: 0.9 }
    ]
  }
}

INSERT INTO Users (usrID, email, password_hash, name, description, is_verified, created_at, last_online)
VALUES
  (1, 'den.pylypen@protonmail.com', '$2a$10$k5meqXdYZNPvomMN8khh9egxTB/AYGU/KBy0Ax553LH/gn3gdbDCu', 'denis pyl', 'sum bs', TRUE, '2026-10-21 21:43:19.389779+02'::TIMESTAMPTZ, '2026-10-21 21:43:19.389779+02'::TIMESTAMPTZ),
  (2, 'a@a.a', '$2a$10$k5meqXdYZNPvomMN8khh9egxTB/AYGU/KBy0Ax553LH/gn3gdbDCu', 'jane doe', '', TRUE, '2026-11-28 13:44:40.849503+01'::TIMESTAMPTZ, '2026-11-28 13:44:40.849503+01'::TIMESTAMPTZ);

INSERT INTO Projects (prjID, usrID, name, description, created_at)
VALUES
  (1, 1, 'proj1', 'hi!', '2026-10-24 22:10:16.285027+02'::TIMESTAMPTZ),
  (2, 1, 'proj2', 'hi!', '2026-10-24 22:11:32.596779+02'::TIMESTAMPTZ),
  (3, 1, 'proj3', 'hi! (this was edited !!)', '2026-10-24 22:06:10.165788+02'::TIMESTAMPTZ);

INSERT INTO Assets (astID, prjID, artID, usrID, hash, asset_type, comment, created_at)
VALUES
  (1, 1, NULL, 2, '844037368937f75d21c65801e3aed4daf934236007066733a5c21f54e76929e9', 'photo'::ASSET_TYPE, 'cool vw phaeton photo!', '2026-12-23 13:43:20.335771+01'::TIMESTAMPTZ),
  (2, 1, NULL, 2, 'a38e2a8a9d7fd6938d3a1df502c61923257131e0c574211a057be768f8849a18', 'video'::ASSET_TYPE, 'some video to dreams dm layer', '2026-12-23 13:47:25.690808+01'::TIMESTAMPTZ),
  (3, 1, NULL, 2, '2b37627a776c9d2bde20acf762725b7e964d1446715016f62bc7a1203ac55bf6', 'sketch'::ASSET_TYPE, 'official infested terran sketch from blizzard for sc2 !!', '2026-12-23 13:49:00.101884+01'::TIMESTAMPTZ);

export const media = (name) => `${import.meta.env.BASE_URL}media/${name}`
export const contestTitle = 'Конкурс гангстерских зарисовок'
export const nomination = { title: 'Лучшая командная работа' }

const percent = new Intl.NumberFormat('ru', { maximumFractionDigits: 1 })

export function resultsFor({ rows, total }) {
  return {
    total,
    rows: rows.map((row) => {
      const share = total ? (row.count / total) * 100 : 0
      return { ...row, winner: row.count > 0 && row.count === rows[0].count, percent: share, label: percent.format(share) + '%' }
    }),
  }
}
